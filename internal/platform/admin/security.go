package admin

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Ruoli sugli oggetti (ruoli del catalogo con l'ambito «object»): sponsor, PMO, demand manager... I processi li
// citano per chiave (passaggi, regole, approvazioni): la chiave non cambia, il nome sì.
// ---------------------------------------------------------------------

var stakeholderKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// StakeholderRole è un ruolo sugli oggetti con i suoi utilizzi.
type StakeholderRole struct {
	ID        string   `json:"id"`
	Key       string   `json:"key"`
	Name      string   `json:"name"`
	Elements  int      `json:"elements"`
	Processes []string `json:"processes"`
	// Capabilities: che cosa il ruolo può fare e chi lo nomina (engine.RoleCaps); vale il predefinito
	// della chiave finché non è dichiarato niente.
	Capabilities engine.RoleCaps `json:"capabilities"`
}

// StakeholderRoleOptions: le scelte per «Chi lo nomina» oltre ai ruoli: i tipi di organo dell'organizzazione.
type StakeholderRoleOptions struct {
	BodyKinds []string `json:"body_kinds"`
}

// ListStakeholderRoles elenca i ruoli sugli oggetti.
func (s *Service) ListStakeholderRoles(ctx context.Context, tenantID string) ([]StakeholderRole, error) {
	out := []StakeholderRole{}
	err := s.read(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			select r.id, r.key, r.name, r.capabilities,
			  (select count(distinct sh.element_id) from role_assignments sh where sh.role_id = r.id and sh.element_id is not null),
			  coalesce((select jsonb_agg(distinct p.name) from process_definitions p
			            join process_versions v on v.tenant_id = p.tenant_id and v.process_id = p.id and v.status in ('published', 'draft')
			            where not p.archived and exists (select 1 from jsonb_path_query(v.definition, 'lax $.**') x
			                                             where jsonb_typeof(x) = 'string' and x #>> '{}' = r.key)), '[]')
			from roles r where 'object' = any(r.scopes) and r.key is not null order by lower(r.name)`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r StakeholderRole
			var procs, caps []byte
			if err := rows.Scan(&r.ID, &r.Key, &r.Name, &caps, &r.Elements, &procs); err != nil {
				return err
			}
			if c, declared := engine.ParseRoleCaps(caps); declared {
				r.Capabilities = c
			} else {
				r.Capabilities, _ = engine.DefaultCapsOf(r.Key)
			}
			if r.Capabilities.AppointedBy == nil {
				r.Capabilities.AppointedBy = []string{}
			}
			_ = json.Unmarshal(procs, &r.Processes)
			if r.Processes == nil {
				r.Processes = []string{}
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// CreateStakeholderRole crea un ruolo sugli oggetti.
func (s *Service) CreateStakeholderRole(ctx context.Context, a Actor, key, name string) (string, error) {
	name = cleanName(name, 80)
	if !stakeholderKeyRe.MatchString(key) {
		return "", invalid("key", "chiave non valida: minuscole, cifre e trattini bassi, iniziale minuscola")
	}
	if name == "" {
		return "", invalid("name", "serve un nome")
	}
	id := db.NewID()
	err := s.tx(ctx, a, func(tx pgx.Tx) error {
		if err := checkRoleFree(ctx, tx, key, name); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "insert into roles (tenant_id, id, key, name, scopes) values (app_tenant(), $1, $2, $3, '{object}')", id, key, name); err != nil {
			if isUnique(err) {
				return invalid("key", "esiste già un ruolo con questa chiave")
			}
			return err
		}
		return a.audit(ctx, tx, "stakeholder_role.create", "stakeholder_role", id, map[string]any{"key": key})
	})
	return id, err
}

// checkRoleFree verifica prima dell'inserimento che chiave e nome siano liberi nel catalogo dei ruoli: un
// errore di unicità a metà transazione la lascerebbe inutilizzabile e non direbbe quale dei due correggere.
func checkRoleFree(ctx context.Context, tx pgx.Tx, key, name string) error {
	var keyTaken, nameTaken bool
	if err := tx.QueryRow(ctx, "select exists (select 1 from roles where key = $1), exists (select 1 from roles where lower(name) = lower($2))",
		key, name).Scan(&keyTaken, &nameTaken); err != nil {
		return err
	}
	if keyTaken {
		return invalid("key", "esiste già un ruolo con questa chiave")
	}
	if nameTaken {
		return invalid("name", "esiste già un ruolo con questo nome")
	}
	return nil
}

// RenameStakeholderRole cambia il nome (la chiave resta: i processi la usano).
func (s *Service) RenameStakeholderRole(ctx context.Context, a Actor, id, name string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	name = cleanName(name, 80)
	if name == "" {
		return invalid("name", "serve un nome")
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "update roles set name = $2 where id = $1 and 'object' = any(scopes)", id, name)
		if err != nil {
			if isUnique(err) {
				return invalid("name", "esiste già un ruolo con questo nome")
			}
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return a.audit(ctx, tx, "stakeholder_role.rename", "stakeholder_role", id, nil)
	})
}

// ---------------------------------------------------------------------
// Politica di sicurezza del tenant
// ---------------------------------------------------------------------

// Security è la politica del tenant.
type Security struct {
	MFAPolicy string     `json:"mfa_policy"` // off | admins | all
	UpdatedAt *time.Time `json:"updated_at"`
	// GroupInheritance: i ruoli di un gruppo valgono anche per i membri dei sottogruppi.
	GroupInheritance bool `json:"group_inheritance"`
	// Quanti membri attivi con password non hanno ancora l'MFA (tra quelli a cui si applica).
	PendingMFA int `json:"pending_mfa"`
}

func (s *Service) GetSecurity(ctx context.Context, tenantID string) (*Security, error) {
	out := &Security{MFAPolicy: "off", GroupInheritance: true}
	err := s.read(ctx, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, "select mfa_policy, updated_at, group_inheritance from tenant_security").Scan(&out.MFAPolicy, &out.UpdatedAt, &out.GroupInheritance)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		return tx.QueryRow(ctx, `select count(*) from members m join accounts a on a.id = m.account_id
			where m.status = 'active' and a.password_hash is not null and a.mfa_enabled_at is null
			  and ($1 = 'all' or ($1 = 'admins' and `+adminHolderSQL+`))`, out.MFAPolicy).Scan(&out.PendingMFA)
	})
	return out, err
}

// SetSecurity cambia la politica MFA. Rendendola più severa si chiudono le sessioni con
// password senza secondo fattore delle persone a cui ora si applica (tranne quella di chi
// fa la modifica): al prossimo accesso attivano o usano l'MFA.
func (s *Service) SetSecurity(ctx context.Context, a Actor, policy string) (int64, error) {
	if policy != "off" && policy != "admins" && policy != "all" {
		return 0, invalid("mfa_policy", "politica non valida: off, admins o all")
	}
	var closed int64
	err := s.tx(ctx, a, func(tx pgx.Tx) error {
		before := "off"
		if err := tx.QueryRow(ctx, "select mfa_policy from tenant_security for update").Scan(&before); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if before == policy {
			return nil
		}
		if _, err := tx.Exec(ctx, `insert into tenant_security (tenant_id, mfa_policy, updated_at, updated_by) values (app_tenant(), $1, now(), $2)
			on conflict (tenant_id) do update set mfa_policy = excluded.mfa_policy, updated_at = now(), updated_by = excluded.updated_by`,
			policy, sqlval.NullableTrim(a.MemberID)); err != nil {
			return err
		}
		if policy != "off" {
			tag, err := tx.Exec(ctx, `delete from sessions s using members m
				where m.account_id = s.account_id and m.status = 'active'
				  and s.auth_method = 'password' and not s.mfa and s.id is distinct from $2::uuid
				  and ($1 = 'all' or `+adminHolderSQL+`)`, policy, sqlval.NullableTrim(a.SessionID))
			if err != nil {
				return err
			}
			closed = tag.RowsAffected()
		}
		return a.audit(ctx, tx, "tenant.security.update", "tenant", a.TenantID, map[string]any{"mfa_policy": policy, "from": before, "sessions_closed": closed})
	})
	return closed, err
}

// SetGroupInheritance attiva o spegne la propagazione dei ruoli lungo la gerarchia dei gruppi.
// I permessi si leggono a ogni richiesta, quindi l'effetto è immediato.
func (s *Service) SetGroupInheritance(ctx context.Context, a Actor, on bool) error {
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		before := true
		if err := tx.QueryRow(ctx, "select group_inheritance from tenant_security for update").Scan(&before); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if before == on {
			return nil
		}
		if _, err := tx.Exec(ctx, `insert into tenant_security (tenant_id, group_inheritance, updated_at, updated_by) values (app_tenant(), $1, now(), $2)
			on conflict (tenant_id) do update set group_inheritance = excluded.group_inheritance, updated_at = now(), updated_by = excluded.updated_by`,
			on, sqlval.NullableTrim(a.MemberID)); err != nil {
			return err
		}
		if !on {
			// Spegnendola un amministratore potrebbe restare senza ruolo: ne deve restare uno.
			if err := ensureAdmin(ctx, tx); err != nil {
				return err
			}
		}
		return a.audit(ctx, tx, "tenant.security.update", "tenant", a.TenantID, map[string]any{"group_inheritance": on, "from": before})
	})
}

// StakeholderRoleBodyKinds elenca i tipi di organo (non archiviato) per la scelta di «Chi lo nomina».
func (s *Service) StakeholderRoleBodyKinds(ctx context.Context, tenantID string) (StakeholderRoleOptions, error) {
	out := StakeholderRoleOptions{BodyKinds: []string{}}
	err := s.read(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select distinct kind from governance_bodies where not archived order by 1`)
		if err != nil {
			return err
		}
		out.BodyKinds, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	return out, err
}

var bodyKindRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}$`)

// SetStakeholderRoleCapabilities salva che cosa il ruolo può fare e chi lo nomina. Scrive sempre le cinque
// caselle esplicite, così un ruolo a cui si toglie tutto non torna ai predefiniti della chiave.
func (s *Service) SetStakeholderRoleCapabilities(ctx context.Context, a Actor, id string, c engine.RoleCaps) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	c.AppointBy = strings.TrimSpace(c.AppointBy)
	if len([]rune(c.AppointBy)) > 80 {
		return invalid("appoint_by", "la fase è troppo lunga")
	}
	seen := map[string]bool{}
	by := []string{}
	for _, k := range c.AppointedBy {
		k = strings.TrimSpace(k)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		switch {
		case k == "admin" || k == "team_lead":
		case strings.HasPrefix(k, "body:"):
			if !bodyKindRe.MatchString(strings.TrimPrefix(k, "body:")) {
				return invalid("appointed_by", "tipo di organo non valido")
			}
		case !stakeholderKeyRe.MatchString(k):
			return invalid("appointed_by", "chi nomina: indica un ruolo, un organo o il responsabile del team")
		}
		by = append(by, k)
	}
	c.AppointedBy = by
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		var key string
		if err := tx.QueryRow(ctx, "select key from roles where id = $1 and 'object' = any(scopes) and key is not null", id).Scan(&key); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		for _, k := range by {
			if k == key {
				return invalid("appointed_by", "un ruolo non può nominare se stesso")
			}
		}
		if _, err := tx.Exec(ctx, "update roles set capabilities = $2::jsonb where id = $1", id, engine.MarshalRoleCaps(c)); err != nil {
			return err
		}
		return a.audit(ctx, tx, "stakeholder_role.capabilities", "stakeholder_role", id, map[string]any{"key": key, "capabilities": json.RawMessage(engine.MarshalRoleCaps(c))})
	})
}
