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
	"regia/internal/platform/tenant/internal/tenantsql"
)

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)

// CreateInput descrive una nuova organizzazione: identificativo (Slug), nome, amministratore iniziale, valuta, lingua e configurazioni iniziali dei moduli (Provision).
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

// Created riporta gli identificativi creati; NewAccount è vero se l'account dell'amministratore non esisteva.
type Created struct {
	TenantID       string
	AdminAccountID string
	AdminMemberID  string
	NewAccount     bool
}

func init() {
	i18n.Register(map[string]i18n.Msg{"tenant.all_members": {It: "Tutti i membri", En: "All members"}})
}

// ErrInitialized: il setup iniziale è già stato fatto, l'istanza non è vuota.
var ErrInitialized = errors.New("istanza già configurata")

// ErrSlugTaken: esiste già un'organizzazione con quell'identificativo.
var ErrSlugTaken = errors.New("esiste già un tenant con questo identificativo")

// Create crea l'organizzazione con i dati di base, l'amministratore e le configurazioni iniziali dei moduli, tutto in una sola transazione con la traccia nel registro. Con FirstInstance fallisce con ErrInitialized se l'istanza non è vuota; con uno Slug già usato, ErrSlugTaken.
func Create(ctx context.Context, d *db.DB, in CreateInput) (Created, error) {
	in, err := normalizeCreateInput(in)
	if err != nil {
		return Created{}, err
	}
	lang := i18n.Norm(in.Language)
	out := Created{TenantID: db.NewID(), AdminMemberID: db.NewID()}

	err = pgx.BeginFunc(ctx, d.Owner, func(tx pgx.Tx) error {
		q := tenantsql.New(tx)
		if in.FirstInstance {
			if err := ensureInstanceEmpty(ctx, tx, q); err != nil {
				return err
			}
		}
		if err := insertTenantRow(ctx, q, in, out.TenantID); err != nil {
			return err
		}
		// Da qui in poi la transazione è legata al nuovo tenant e soggetta alla RLS (audit compreso).
		if err := bindTenant(ctx, tx, out.TenantID); err != nil {
			return err
		}
		if err := seedTenantBase(ctx, tx, q, in, lang, &out); err != nil {
			return err
		}
		if err := provisionTenant(ctx, tx, in, lang, out.AdminMemberID); err != nil {
			return err
		}
		if in.FirstInstance {
			if err := promoteFirstAdmin(ctx, tx, q, out); err != nil {
				return err
			}
		}
		return audit.AppendPayload(ctx, tx, audit.Event{
			Action: "tenant.create", EntityType: "tenant", EntityID: out.TenantID,
			ActorAccountID: out.AdminAccountID, ActorMemberID: out.AdminMemberID,
		}, createPayload{Slug: in.Slug, BaseCurrency: in.BaseCurrency, FirstInstance: in.FirstInstance})
	})
	return out, err
}

// normalizeCreateInput ripulisce e convalida i dati di ingresso prima di aprire la transazione.
func normalizeCreateInput(in CreateInput) (CreateInput, error) {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.AdminEmail = strings.ToLower(strings.TrimSpace(in.AdminEmail))
	if !slugRe.MatchString(in.Slug) {
		return in, fmt.Errorf("identificativo non valido %q: minuscole, cifre e trattini, 2-63 caratteri", in.Slug)
	}
	if strings.TrimSpace(in.Name) == "" || in.AdminEmail == "" || !strings.Contains(in.AdminEmail, "@") {
		return in, errors.New("servono nome del tenant ed email dell'amministratore")
	}
	if in.AdminName == "" {
		in.AdminName = in.AdminEmail
	}
	if in.BaseCurrency == "" {
		in.BaseCurrency = "EUR"
	}
	if in.Language != "" && !i18n.OK(in.Language) {
		return in, fmt.Errorf("lingua non supportata %q", in.Language)
	}
	return in, nil
}

// ensureInstanceEmpty rende atomico il controllo di istanza vuota per la prima organizzazione.
func ensureInstanceEmpty(ctx context.Context, tx pgx.Tx, q *tenantsql.Queries) error {
	// Il blocco di tabella non ha una forma in sqlc: serve a rendere atomico il controllo di istanza vuota.
	if _, err := tx.Exec(ctx, "lock table tenants, accounts in share row exclusive mode"); err != nil {
		return err
	}
	used, err := q.InstanceUsed(ctx)
	if err != nil {
		return err
	}
	if used {
		return ErrInitialized
	}
	return nil
}

// insertTenantRow scrive la riga del tenant e traduce la collisione di identificativo in ErrSlugTaken.
func insertTenantRow(ctx context.Context, q *tenantsql.Queries, in CreateInput, tenantID string) error {
	if err := q.InsertTenant(ctx, tenantsql.InsertTenantParams{ID: tenantID, Slug: in.Slug, Name: in.Name, BaseCurrency: in.BaseCurrency}); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrSlugTaken
		}
		return err
	}
	return nil
}

// seedTenantBase crea ruoli, gruppo di tutti i membri, lingua e l'amministratore iniziale.
func seedTenantBase(ctx context.Context, tx pgx.Tx, q *tenantsql.Queries, in CreateInput, lang string, out *Created) error {
	roleIDs, err := seedRoles(ctx, tx, out.TenantID, lang)
	if err != nil {
		return err
	}
	allMembers := db.NewID()
	if err := q.InsertAllMembersGroup(ctx, tenantsql.InsertAllMembersGroupParams{TenantID: out.TenantID, ID: allMembers, Name: i18n.T(lang, "tenant.all_members")}); err != nil {
		return err
	}
	if in.Language != "" {
		if err := q.InsertTenantLanguage(ctx, tenantsql.InsertTenantLanguageParams{TenantID: out.TenantID, Locale: lang}); err != nil {
			return err
		}
	}
	if err := ensureAdminAccount(ctx, q, in, out); err != nil {
		return err
	}
	return seedAdmin(ctx, q, in, *out, allMembers, roleIDs["tenant_admin"])
}

// provisionTenant applica i tipi base, la configurazione iniziale, i prefissi e la lingua dei dati di partenza.
func provisionTenant(ctx context.Context, tx pgx.Tx, in CreateInput, lang, adminMemberID string) error {
	// I tipi base di collegamento servono a ogni organizzazione (collegamenti dalla scheda). L'ambiente di prova
	// nasce vuoto (nessuna configurazione iniziale) e li riceve copiando quelli del principale.
	if len(in.Provision) > 0 {
		if err := engine.EnsureBaseRelations(ctx, tx); err != nil {
			return err
		}
	}
	for _, p := range in.Provision {
		if err := p(ctx, tx, adminMemberID); err != nil {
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
	return nil
}

// promoteFirstAdmin promuove ad amministratore di piattaforma l'account della prima istanza.
func promoteFirstAdmin(ctx context.Context, tx pgx.Tx, q *tenantsql.Queries, out Created) error {
	if !out.NewAccount {
		return ErrInitialized
	}
	// Il ruolo applicativo non può promuovere un account: si torna al proprietario per la sola promozione.
	if _, err := tx.Exec(ctx, "reset role"); err != nil {
		return err
	}
	if err := q.MarkPlatformAdmin(ctx, out.AdminAccountID); err != nil {
		return err
	}
	return bindTenant(ctx, tx, out.TenantID)
}

// seedRoles crea i ruoli di sistema del tenant appena nato e restituisce gli id di quelli
// di organizzazione per chiave.
func seedRoles(ctx context.Context, tx pgx.Tx, tenantID, lang string) (map[string]string, error) {
	q := tenantsql.New(tx)
	roleIDs := map[string]string{}
	for _, r := range rbac.SystemRoles {
		id := db.NewID()
		roleIDs[r.Key] = id
		if err := q.InsertSystemRole(ctx, tenantsql.InsertSystemRoleParams{TenantID: tenantID, ID: id, Key: r.Key, Name: i18n.Name(lang, r.Name),
			Permissions: r.Permissions, Delegable: slices.Contains(rbac.DelegableRoles, r.Key)}); err != nil {
			return nil, err
		}
	}
	if err := ensureExternalReviewer(ctx, tx, lang); err != nil {
		return nil, err
	}
	if err := ensureDiscoveryRoles(ctx, tx, lang); err != nil {
		return nil, err
	}
	for _, r := range rbac.ImplicitUnitRoles {
		if err := q.InsertImplicitUnitRole(ctx, tenantsql.InsertImplicitUnitRoleParams{TenantID: tenantID, Key: r.Key, Name: i18n.Name(lang, r.Name),
			Permissions: r.Permissions, Delegable: slices.Contains(rbac.DelegableRoles, r.Key)}); err != nil {
			return nil, err
		}
	}
	if err := q.InsertSupplierRole(ctx, tenantsql.InsertSupplierRoleParams{TenantID: tenantID, Key: rbac.SupplierRole.Key, Name: i18n.Name(lang, rbac.SupplierRole.Name)}); err != nil {
		return nil, err
	}
	for _, r := range rbac.UnitRoles {
		if err := q.InsertUnitRole(ctx, tenantsql.InsertUnitRoleParams{TenantID: tenantID, Key: r.Key, Name: i18n.Name(lang, r.Name),
			Permissions: append([]string{}, r.Permissions...)}); err != nil {
			return nil, err
		}
	}
	return roleIDs, ensureConfigManagerRoles(ctx, tx, lang)
}

// ensureAdminAccount riusa l'account dell'amministratore se esiste (un consulente può stare su più
// tenant) o lo crea con la password iniziale.
func ensureAdminAccount(ctx context.Context, q *tenantsql.Queries, in CreateInput, out *Created) error {
	var err error
	out.AdminAccountID, err = q.AccountIDByEmail(ctx, in.AdminEmail)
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
		return q.InsertAccountWithPassword(ctx, tenantsql.InsertAccountWithPasswordParams{ID: out.AdminAccountID, Email: in.AdminEmail, PasswordHash: hash, DisplayName: in.AdminName})
	default:
		return err
	}
}

// seedAdmin crea la società (se richiesta) e l'amministratore con il suo ruolo. La società nasce prima
// dell'amministratore, così ne fa parte anche lui.
func seedAdmin(ctx context.Context, q *tenantsql.Queries, in CreateInput, out Created, allMembers, adminRoleID string) error {
	if in.Company {
		if err := q.InsertCompanyUnit(ctx, tenantsql.InsertCompanyUnitParams{TenantID: out.TenantID, Name: in.Name}); err != nil {
			return err
		}
	}
	if err := q.InsertAdminMember(ctx, tenantsql.InsertAdminMemberParams{TenantID: out.TenantID, ID: out.AdminMemberID, AccountID: out.AdminAccountID,
		DisplayName: in.AdminName, Email: in.AdminEmail}); err != nil {
		return err
	}
	if err := q.InsertGroupMember(ctx, tenantsql.InsertGroupMemberParams{TenantID: out.TenantID, GroupID: allMembers, MemberID: out.AdminMemberID}); err != nil {
		return err
	}
	return q.InsertAdminAssignment(ctx, tenantsql.InsertAdminAssignmentParams{TenantID: out.TenantID, ID: db.NewID(), RoleID: adminRoleID, MemberID: out.AdminMemberID})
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

// AddMember aggiunge una persona a un'organizzazione identificata da TenantSlug, creando l'account con la password se non esiste. Valori mancanti: nome = email, tipo «standard». Restituisce l'identificativo del membro; errore se è già membro.
func AddMember(ctx context.Context, d *db.DB, in MemberInput) (memberID string, err error) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if in.Name == "" {
		in.Name = in.Email
	}
	if in.MemberType == "" {
		in.MemberType = "standard"
	}
	err = pgx.BeginFunc(ctx, d.Owner, func(tx pgx.Tx) error {
		q := tenantsql.New(tx)
		tenantID, err := q.TenantIDBySlug(ctx, in.TenantSlug)
		if err != nil {
			return fmt.Errorf("tenant %q inesistente", in.TenantSlug)
		}
		if err := bindTenant(ctx, tx, tenantID); err != nil {
			return err
		}
		accountID, err := q.AccountIDByEmail(ctx, in.Email)
		if errors.Is(err, pgx.ErrNoRows) {
			hash, err := auth.HashPassword(in.Password)
			if err != nil {
				return err
			}
			accountID = db.NewID()
			if err := q.InsertAccountWithPassword(ctx, tenantsql.InsertAccountWithPasswordParams{ID: accountID, Email: in.Email, PasswordHash: hash, DisplayName: in.Name}); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		memberID = db.NewID()
		if err := q.InsertMemberOfType(ctx, tenantsql.InsertMemberOfTypeParams{TenantID: tenantID, ID: memberID, AccountID: accountID,
			DisplayName: in.Name, Email: in.Email, MemberType: in.MemberType}); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return errors.New("questa persona è già membro del tenant")
			}
			return err
		}
		if err := addMemberships(ctx, q, tenantID, memberID, in); err != nil {
			return err
		}
		return audit.AppendPayload(ctx, tx, audit.Event{Action: "member.add", EntityType: "member", EntityID: memberID, ActorAccountID: ""},
			memberAddPayload{Roles: in.Roles, Groups: in.Groups, MemberType: in.MemberType})
	})
	return memberID, err
}

// addMemberships inserisce la persona nei gruppi, nelle unità e nei ruoli richiesti.
func addMemberships(ctx context.Context, q *tenantsql.Queries, tenantID, memberID string, in MemberInput) error {
	// Una persona del fornitore non entra nei gruppi (il database la scarta: migrazione 0231).
	if err := q.AddToGroupsByName(ctx, tenantsql.AddToGroupsByNameParams{TenantID: tenantID, MemberID: memberID, Names: in.Groups}); err != nil {
		return err
	}
	if len(in.Units) > 0 && in.MemberType != "supplier" {
		if err := q.AddToUnits(ctx, tenantsql.AddToUnitsParams{TenantID: tenantID, MemberID: memberID, Units: in.Units}); err != nil {
			return err
		}
	}
	for _, r := range in.Roles {
		n, err := q.AssignRoleByKey(ctx, tenantsql.AssignRoleByKeyParams{TenantID: tenantID, ID: db.NewID(), MemberID: memberID, Key: r})
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("ruolo %q inesistente", r)
		}
	}
	return nil
}

// Provision applica le configurazioni iniziali dei moduli a un tenant esistente
// (i provisioner sono idempotenti). Serve dopo un aggiornamento che aggiunge un modulo.
func Provision(ctx context.Context, d *db.DB, slug string, ps []Provisioner) error {
	return pgx.BeginFunc(ctx, d.Owner, func(tx pgx.Tx) error {
		admin, err := tenantsql.New(tx).TenantAdminBySlug(ctx, slug)
		if err != nil {
			return fmt.Errorf("tenant %q inesistente o senza amministratore", slug)
		}
		tenantID, adminID := admin.TenantID, admin.MemberID
		if err := bindTenant(ctx, tx, tenantID); err != nil {
			return err
		}
		// I ruoli di sistema aggiunti dopo la creazione del tenant (es. architetto,
		// amministratore di processo); quelli esistenti non si toccano: il tenant può averli modificati.
		lang, err := i18n.TenantLang(ctx, tx)
		if err != nil {
			return err
		}
		q := tenantsql.New(tx)
		for _, r := range rbac.SystemRoles {
			if err := q.EnsureSystemRole(ctx, tenantsql.EnsureSystemRoleParams{ID: db.NewID(), Key: r.Key, Name: i18n.Name(lang, r.Name), Permissions: r.Permissions}); err != nil {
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

type createPayload struct {
	Slug          string `json:"slug"`
	BaseCurrency  string `json:"base_currency"`
	FirstInstance bool   `json:"first_instance"`
}

// memberAddPayload: le liste nulle restano null nel registro, come prima.
type memberAddPayload struct {
	Roles      []string `json:"roles"`
	Groups     []string `json:"groups"`
	MemberType string   `json:"member_type"`
}
