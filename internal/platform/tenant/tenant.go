package tenant

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
)

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)

type CreateInput struct {
	// FirstInstance è riservato al setup con codice locale. Il controllo e la
	// promozione del primo account sono atomici anche rispetto alla CLI.
	FirstInstance bool
	Slug          string
	Name          string
	AdminEmail    string
	AdminName     string
	// AdminPassword serve solo se l'account non esiste ancora.
	AdminPassword string
	BaseCurrency  string
	// Language è la lingua del tenant: i nomi dei dati di partenza (tipi, ruoli, spazi, campi,
	// processi…) nascono in quella lingua e diventa la predefinita del tenant (tenant_language).
	// Vuoto = italiano, senza una scelta registrata.
	Language string
	// Provision sono le configurazioni iniziali dei moduli, eseguite nella stessa
	// transazione (es. spazio e ciclo di vita del demand).
	Provision []Provisioner
	// Company crea la società in cima all'albero, con Collaboratore come ruolo d'appartenenza: chi entra
	// nell'organizzazione ne fa parte (members_join_company) e lavora senza configurare niente. Lo chiedono
	// i percorsi che aprono un'organizzazione vera; le prove e le organizzazioni d'esempio già strutturate no.
	Company bool
}

// Provisioner configura un modulo in un tenant appena creato; tx è già legata al tenant.
type Provisioner func(ctx context.Context, tx pgx.Tx, adminMemberID string) error

type Created struct {
	TenantID       string
	AdminAccountID string
	AdminMemberID  string
	NewAccount     bool
}

func init() {
	i18n.Register(map[string]i18n.Msg{"tenant.all_members": {It: "Tutti i membri", En: "All members"}})
}

var ErrInitialized = errors.New("istanza già configurata")

var ErrSlugTaken = errors.New("esiste già un tenant con questo identificativo")

func Create(ctx context.Context, d *db.DB, in CreateInput) (Created, error) {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.AdminEmail = strings.ToLower(strings.TrimSpace(in.AdminEmail))
	if !slugRe.MatchString(in.Slug) {
		return Created{}, fmt.Errorf("identificativo non valido %q: minuscole, cifre e trattini, 2-63 caratteri", in.Slug)
	}
	if strings.TrimSpace(in.Name) == "" || in.AdminEmail == "" || !strings.Contains(in.AdminEmail, "@") {
		return Created{}, errors.New("servono nome del tenant ed email dell'amministratore")
	}
	if in.AdminName == "" {
		in.AdminName = in.AdminEmail
	}
	if in.BaseCurrency == "" {
		in.BaseCurrency = "EUR"
	}
	if in.Language != "" && !i18n.OK(in.Language) {
		return Created{}, fmt.Errorf("lingua non supportata %q", in.Language)
	}
	lang := i18n.Norm(in.Language)
	out := Created{TenantID: db.NewID(), AdminMemberID: db.NewID()}

	err := pgx.BeginFunc(ctx, d.Owner, func(tx pgx.Tx) error {
		if in.FirstInstance {
			if _, err := tx.Exec(ctx, "lock table tenants, accounts in share row exclusive mode"); err != nil {
				return err
			}
			var used bool
			if err := tx.QueryRow(ctx, "select exists(select from tenants) or exists(select from accounts)").Scan(&used); err != nil {
				return err
			}
			if used {
				return ErrInitialized
			}
		}
		if _, err := tx.Exec(ctx, "insert into tenants (id, slug, name, base_currency) values ($1, $2, $3, $4)",
			out.TenantID, in.Slug, in.Name, in.BaseCurrency); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return ErrSlugTaken
			}
			return err
		}
		// Da qui in poi la transazione è legata al nuovo tenant e soggetta alla RLS (audit compreso).
		if err := bindTenant(ctx, tx, out.TenantID); err != nil {
			return err
		}

		roleIDs := map[string]string{}
		for _, r := range rbac.SystemRoles {
			id := db.NewID()
			roleIDs[r.Key] = id
			if _, err := tx.Exec(ctx, "insert into roles (tenant_id, id, key, name, permissions, delegable) values ($1, $2, $3, $4, $5, $6)",
				out.TenantID, id, r.Key, i18n.Name(lang, r.Name), r.Permissions, slices.Contains(rbac.DelegableRoles, r.Key)); err != nil {
				return err
			}
		}
		if err := ensureExternalReviewer(ctx, tx, lang); err != nil {
			return err
		}
		if err := ensureDiscoveryRoles(ctx, tx, lang); err != nil {
			return err
		}
		for _, r := range rbac.ImplicitUnitRoles {
			if _, err := tx.Exec(ctx, "insert into roles (tenant_id, key, name, permissions, scopes, delegable) values ($1, $2, $3, $4, '{unit}', $5)",
				out.TenantID, r.Key, i18n.Name(lang, r.Name), r.Permissions, slices.Contains(rbac.DelegableRoles, r.Key)); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "insert into roles (tenant_id, key, name, scopes) values ($1, $2, $3, '{object}')",
			out.TenantID, rbac.SupplierRole.Key, i18n.Name(lang, rbac.SupplierRole.Name)); err != nil {
			return err
		}
		for _, r := range rbac.UnitRoles {
			if _, err := tx.Exec(ctx, "insert into roles (tenant_id, key, name, permissions, scopes, delegable) values ($1, $2, $3, $4, '{unit}', true)",
				out.TenantID, r.Key, i18n.Name(lang, r.Name), append([]string{}, r.Permissions...)); err != nil {
				return err
			}
		}
		if err := ensureConfigManagerRoles(ctx, tx, lang); err != nil {
			return err
		}
		allMembers := db.NewID()
		if _, err := tx.Exec(ctx, "insert into groups (tenant_id, id, name, system_kind) values ($1, $2, $3, 'all_members')",
			out.TenantID, allMembers, i18n.T(lang, "tenant.all_members")); err != nil {
			return err
		}
		if in.Language != "" {
			if _, err := tx.Exec(ctx, "insert into tenant_language (tenant_id, locale) values ($1, $2)", out.TenantID, lang); err != nil {
				return err
			}
		}

		// Account: si riusa se esiste (un consulente può stare su più tenant).
		err := tx.QueryRow(ctx, "select id from accounts where lower(email) = $1", in.AdminEmail).Scan(&out.AdminAccountID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			if in.AdminPassword == "" {
				return errors.New("l'account non esiste: serve una password iniziale")
			}
			hash, err := auth.HashPassword(in.AdminPassword)
			if err != nil {
				return err
			}
			out.AdminAccountID, out.NewAccount = db.NewID(), true
			if _, err := tx.Exec(ctx, "insert into accounts (id, email, password_hash, display_name) values ($1, $2, $3, $4)",
				out.AdminAccountID, in.AdminEmail, hash, in.AdminName); err != nil {
				return err
			}
		case err != nil:
			return err
		}

		// La società nasce prima dell'amministratore, così ne fa parte anche lui.
		if in.Company {
			if _, err := tx.Exec(ctx, `insert into org_units (tenant_id, name, kind, member_role_id)
				select $1, $2, 'company', id from roles where tenant_id = $1 and key = 'contributor'`, out.TenantID, in.Name); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "insert into members (tenant_id, id, account_id, display_name, email) values ($1, $2, $3, $4, $5)",
			out.TenantID, out.AdminMemberID, out.AdminAccountID, in.AdminName, in.AdminEmail); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "insert into group_members (tenant_id, group_id, member_id) values ($1, $2, $3)",
			out.TenantID, allMembers, out.AdminMemberID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "insert into role_assignments (tenant_id, id, role_id, member_id) values ($1, $2, $3, $4)",
			out.TenantID, db.NewID(), roleIDs["tenant_admin"], out.AdminMemberID); err != nil {
			return err
		}
		// I tipi base di collegamento servono a ogni organizzazione (collegamenti dalla scheda). L'ambiente di prova
		// nasce vuoto (nessuna configurazione iniziale) e li riceve copiando quelli del principale.
		if len(in.Provision) > 0 {
			if err := engine.EnsureBaseRelations(ctx, tx); err != nil {
				return err
			}
		}
		for _, p := range in.Provision {
			if err := p(ctx, tx, out.AdminMemberID); err != nil {
				return fmt.Errorf("configurazione iniziale: %w", err)
			}
		}
		// I tipi secondari standard ricevono il prefisso fisso della chiave (engine/keys.go).
		if err := engine.EnsureRefPrefixes(ctx, tx, ""); err != nil {
			return err
		}
		if err := Localize(ctx, tx, lang); err != nil {
			return fmt.Errorf("lingua dei dati di partenza: %w", err)
		}
		if in.FirstInstance {
			if !out.NewAccount {
				return ErrInitialized
			}
			if _, err := tx.Exec(ctx, "reset role"); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "update accounts set is_platform_admin=true where id=$1", out.AdminAccountID); err != nil {
				return err
			}
			if err := bindTenant(ctx, tx, out.TenantID); err != nil {
				return err
			}
		}
		return audit.Append(ctx, tx, audit.Event{
			Action: "tenant.create", EntityType: "tenant", EntityID: out.TenantID,
			ActorAccountID: out.AdminAccountID, ActorMemberID: out.AdminMemberID,
			Payload: map[string]any{"slug": in.Slug, "base_currency": in.BaseCurrency, "first_instance": in.FirstInstance},
		})
	})
	return out, err
}

// MemberInput aggiunge una persona a un tenant (comando di amministrazione e test).
// Gli inviti via email con link arriveranno con il modulo di notifiche.
type MemberInput struct {
	TenantSlug string
	Email      string
	Name       string
	Password   string   // solo se l'account non esiste ancora
	MemberType string   // standard (default) | requester | service | supplier (poi membro della sua unità fornitore)
	Roles      []string // chiavi dei ruoli di tenant, es. editor, finance
	Groups     []string // nomi dei gruppi, es. "Demand management"
	Units      []string // codici o nomi delle unità dell'albero di cui è membro, es. il team valutatore "security"
}

func AddMember(ctx context.Context, d *db.DB, in MemberInput) (memberID string, err error) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if in.Name == "" {
		in.Name = in.Email
	}
	if in.MemberType == "" {
		in.MemberType = "standard"
	}
	err = pgx.BeginFunc(ctx, d.Owner, func(tx pgx.Tx) error {
		var tenantID string
		if err := tx.QueryRow(ctx, "select id from tenants where slug = $1", in.TenantSlug).Scan(&tenantID); err != nil {
			return fmt.Errorf("tenant %q inesistente", in.TenantSlug)
		}
		if err := bindTenant(ctx, tx, tenantID); err != nil {
			return err
		}
		var accountID string
		err := tx.QueryRow(ctx, "select id from accounts where lower(email) = $1", in.Email).Scan(&accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			hash, err := auth.HashPassword(in.Password)
			if err != nil {
				return err
			}
			accountID = db.NewID()
			if _, err := tx.Exec(ctx, "insert into accounts (id, email, password_hash, display_name) values ($1, $2, $3, $4)",
				accountID, in.Email, hash, in.Name); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		memberID = db.NewID()
		if _, err := tx.Exec(ctx, `insert into members (tenant_id, id, account_id, display_name, email, member_type) values ($1, $2, $3, $4, $5, $6)`,
			tenantID, memberID, accountID, in.Name, in.Email, in.MemberType); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return errors.New("questa persona è già membro del tenant")
			}
			return err
		}
		// Una persona del fornitore non entra nei gruppi (il database la scarta: migrazione 0231).
		if _, err := tx.Exec(ctx, `insert into group_members (tenant_id, group_id, member_id)
			select $1, id, $2 from groups where system_kind = 'all_members' or name = any($3)`, tenantID, memberID, in.Groups); err != nil {
			return err
		}
		if len(in.Units) > 0 && in.MemberType != "supplier" {
			if _, err := tx.Exec(ctx, `insert into unit_members (tenant_id, unit_id, member_id)
				select $1, id, $2 from org_units where kind <> 'supplier' and (code = any($3) or name = any($3)) on conflict do nothing`,
				tenantID, memberID, in.Units); err != nil {
				return err
			}
		}
		for _, r := range in.Roles {
			tag, err := tx.Exec(ctx, `insert into role_assignments (tenant_id, id, role_id, member_id)
				select $1, $2, id, $3 from roles where key = $4`, tenantID, db.NewID(), memberID, r)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return fmt.Errorf("ruolo %q inesistente", r)
			}
		}
		return audit.Append(ctx, tx, audit.Event{Action: "member.add", EntityType: "member", EntityID: memberID,
			ActorAccountID: "", Payload: map[string]any{"roles": in.Roles, "groups": in.Groups, "member_type": in.MemberType}})
	})
	return memberID, err
}

// Provision applica le configurazioni iniziali dei moduli a un tenant esistente
// (i provisioner sono idempotenti). Serve dopo un aggiornamento che aggiunge un modulo.
func Provision(ctx context.Context, d *db.DB, slug string, ps []Provisioner) error {
	return pgx.BeginFunc(ctx, d.Owner, func(tx pgx.Tx) error {
		var tenantID, adminID string
		err := tx.QueryRow(ctx, `select t.id, ra.member_id from tenants t
			join roles r on r.tenant_id = t.id and r.key = 'tenant_admin'
			join role_assignments ra on ra.tenant_id = t.id and ra.role_id = r.id and ra.member_id is not null
				and ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
			where t.slug = $1 order by ra.created_at limit 1`, slug).Scan(&tenantID, &adminID)
		if err != nil {
			return fmt.Errorf("tenant %q inesistente o senza amministratore", slug)
		}
		if err := bindTenant(ctx, tx, tenantID); err != nil {
			return err
		}
		// I ruoli di sistema aggiunti dopo la creazione del tenant (es. architetto,
		// amministratore di processo); quelli esistenti non si toccano: il tenant può averli modificati.
		lang, err := i18n.TenantLang(ctx, tx)
		if err != nil {
			return err
		}
		for _, r := range rbac.SystemRoles {
			if _, err := tx.Exec(ctx, `insert into roles (tenant_id, id, key, name, permissions) values (app_tenant(), $1, $2, $3, $4)
				on conflict (tenant_id, key) where key is not null do nothing`, db.NewID(), r.Key, i18n.Name(lang, r.Name), r.Permissions); err != nil {
				return err
			}
		}
		if err := ensureExternalReviewer(ctx, tx, lang); err != nil {
			return err
		}
		if err := ensureDiscoveryRoles(ctx, tx, lang); err != nil {
			return err
		}
		for _, p := range ps {
			if err := p(ctx, tx, adminID); err != nil {
				return err
			}
		}
		if err := engine.EnsureRefPrefixes(ctx, tx, ""); err != nil {
			return err
		}
		// Un tenant in inglese: i tipi, i campi e i processi aggiunti ora ricevono i nomi inglesi.
		return Localize(ctx, tx, lang)
	})
}

// bindTenant lega la transazione del ruolo di piattaforma a un tenant e la fa
// proseguire con il ruolo applicativo: il proprietario dello schema è superuser e
// scavalcherebbe la RLS, vedendo i dati di tutti i tenant. Da qui in poi valgono le
// stesse regole delle richieste HTTP.
func bindTenant(ctx context.Context, tx pgx.Tx, tenantID string) error {
	if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", tenantID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "set local role mytrack_app")
	return err
}
