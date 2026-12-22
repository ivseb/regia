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
	"regia/internal/platform/admin/internal/rolesql"
	"regia/internal/platform/db"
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
		rows, err := rolesql.New(tx).ListStakeholderRoles(ctx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			r := StakeholderRole{ID: row.ID, Key: row.Key, Name: row.Name, Elements: int(row.Elements)}
			if c, declared := engine.ParseRoleCaps(row.Capabilities); declared {
				r.Capabilities = c
			} else {
				r.Capabilities, _ = engine.DefaultCapsOf(r.Key)
			}
			if r.Capabilities.AppointedBy == nil {
				r.Capabilities.AppointedBy = []string{}
			}
			_ = json.Unmarshal(row.Processes, &r.Processes)
			if r.Processes == nil {
				r.Processes = []string{}
			}
			out = append(out, r)
		}
		return nil
	})
	return out, err
}

// stakeholderRolePayload è il registro della creazione di un ruolo sugli oggetti.
type stakeholderRolePayload struct {
	Key string `json:"key"`
}

// stakeholderCapsPayload è il registro del cambio di capacità di un ruolo sugli oggetti.
type stakeholderCapsPayload struct {
	Key          string          `json:"key"`
	Capabilities json.RawMessage `json:"capabilities"`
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
		if err := rolesql.New(tx).InsertStakeholderRole(ctx, rolesql.InsertStakeholderRoleParams{ID: id, Key: key, Name: name}); err != nil {
			if isUnique(err) {
				return invalid("key", "esiste già un ruolo con questa chiave")
			}
			return err
		}
		return a.audit(ctx, tx, "stakeholder_role.create", "stakeholder_role", id, stakeholderRolePayload{Key: key})
	})
	return id, err
}

// checkRoleFree verifica prima dell'inserimento che chiave e nome siano liberi nel catalogo dei ruoli: un
// errore di unicità a metà transazione la lascerebbe inutilizzabile e non direbbe quale dei due correggere.
func checkRoleFree(ctx context.Context, tx pgx.Tx, key, name string) error {
	taken, err := rolesql.New(tx).RoleKeyAndNameTaken(ctx, rolesql.RoleKeyAndNameTakenParams{Key: key, Name: name})
	if err != nil {
		return err
	}
	if taken.KeyTaken {
		return invalid("key", "esiste già un ruolo con questa chiave")
	}
	if taken.NameTaken {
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
		n, err := rolesql.New(tx).RenameStakeholderRole(ctx, rolesql.RenameStakeholderRoleParams{ID: id, Name: name})
		if err != nil {
			if isUnique(err) {
				return invalid("name", "esiste già un ruolo con questo nome")
			}
			return err
		}
		if n == 0 {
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
	// Quanti membri attivi con password non hanno ancora l'MFA (tra quelli a cui si applica).
	PendingMFA int `json:"pending_mfa"`
}

// GetSecurity legge la politica MFA dell'organizzazione (off, admins o all; «off» se mai impostata) e quante persone con password, tra quelle a cui si applica, non hanno ancora attivato l'MFA.
func (s *Service) GetSecurity(ctx context.Context, tenantID string) (*Security, error) {
	out := &Security{MFAPolicy: "off"}
	err := s.read(ctx, tenantID, func(tx pgx.Tx) error {
		q := rolesql.New(tx)
		sec, err := q.TenantSecurity(ctx)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil {
			out.MFAPolicy, out.UpdatedAt = sec.MfaPolicy, &sec.UpdatedAt
		}
		pending, err := q.CountPendingMFA(ctx, out.MFAPolicy)
		out.PendingMFA = int(pending)
		return err
	})
	return out, err
}

// securityUpdatedPayload è il registro del cambio di politica MFA.
type securityUpdatedPayload struct {
	MFAPolicy      string `json:"mfa_policy"`
	From           string `json:"from"`
	SessionsClosed int64  `json:"sessions_closed"`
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
		q := rolesql.New(tx)
		before := "off"
		cur, err := q.TenantSecurityForUpdate(ctx)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil {
			before = cur
		}
		if before == policy {
			return nil
		}
		if err := q.UpsertTenantSecurity(ctx, rolesql.UpsertTenantSecurityParams{Policy: policy, UpdatedBy: optionalTrim(a.MemberID)}); err != nil {
			return err
		}
		if policy != "off" {
			if closed, err = q.CloseUnprotectedSessions(ctx, rolesql.CloseUnprotectedSessionsParams{Policy: policy, KeepSession: optionalTrim(a.SessionID)}); err != nil {
				return err
			}
		}
		return a.audit(ctx, tx, "tenant.security.update", "tenant", a.TenantID, securityUpdatedPayload{MFAPolicy: policy, From: before, SessionsClosed: closed})
	})
	return closed, err
}

// StakeholderRoleBodyKinds elenca i tipi di organo (non archiviato) per la scelta di «Chi lo nomina».
func (s *Service) StakeholderRoleBodyKinds(ctx context.Context, tenantID string) (StakeholderRoleOptions, error) {
	out := StakeholderRoleOptions{BodyKinds: []string{}}
	err := s.read(ctx, tenantID, func(tx pgx.Tx) (err error) {
		out.BodyKinds, err = rolesql.New(tx).StakeholderRoleBodyKinds(ctx)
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
		q := rolesql.New(tx)
		key, err := q.StakeholderRoleKey(ctx, id)
		if err != nil {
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
		caps := engine.MarshalRoleCaps(c)
		if err := q.SetStakeholderRoleCapabilities(ctx, rolesql.SetStakeholderRoleCapabilitiesParams{ID: id, Capabilities: caps}); err != nil {
			return err
		}
		return a.audit(ctx, tx, "stakeholder_role.capabilities", "stakeholder_role", id, stakeholderCapsPayload{Key: key, Capabilities: caps})
	})
}
