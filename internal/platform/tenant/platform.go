package tenant

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/tenant/internal/tenantsql"
)

// Operazioni di piattaforma: riguardano l'istanza, non un'organizzazione. Usano il ruolo
// proprietario (nessun tenant attivo) e le chiama solo chi è superamministratore.

// ValidSlug dice se l'identificativo è ammesso (minuscole, cifre e trattini, 2-63 caratteri).
func ValidSlug(s string) bool { return slugRe.MatchString(s) }

// Summary è una riga dell'elenco delle organizzazioni dell'istanza.
type Summary struct {
	ID           string    `json:"id"`
	Slug         string    `json:"slug"`
	Name         string    `json:"name"`
	Language     string    `json:"language"`
	BaseCurrency string    `json:"base_currency"`
	Members      int       `json:"members"`
	CreatedAt    time.Time `json:"created_at"`
	// Status: «active», «suspended» (nessuno entra, i dati restano) o «offboarding».
	Status string `json:"status"`
}

// List elenca tutte le organizzazioni dell'istanza con il numero di membri.
func List(ctx context.Context, d *db.DB) ([]Summary, error) {
	rows, err := tenantsql.New(d.Owner).ListTenants(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Summary, 0, len(rows))
	for _, r := range rows {
		s := Summary{ID: r.ID, Slug: r.Slug, Name: r.Name, Language: r.Language, BaseCurrency: r.BaseCurrency, Members: int(r.Members), CreatedAt: r.CreatedAt, Status: r.Status}
		if s.Language == "" {
			s.Language = i18n.Default
		}
		out = append(out, s)
	}
	return out, nil
}

// SetPlatformAdmin dà o toglie il ruolo di superamministratore dell'istanza a un account esistente.
func SetPlatformAdmin(ctx context.Context, d *db.DB, email string, on bool) error {
	email = strings.ToLower(strings.TrimSpace(email))
	n, err := tenantsql.New(d.Owner).SetPlatformAdmin(ctx, tenantsql.SetPlatformAdminParams{IsAdmin: on, Email: email})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("account %q inesistente", email)
	}
	return nil
}

// ErrNotFound: l'organizzazione non esiste.
var ErrNotFound = errors.New("organizzazione inesistente")

// Actor è chi compie un'operazione di piattaforma su un tenant: l'account del superamministratore
// e, se ne fa parte, il suo membro in quel tenant.
type Actor struct {
	AccountID string
	MemberID  string
}

// Rename cambia il nome di un'organizzazione (l'identificativo non cambia). Evento tenant.update
// nell'audit di quel tenant.
func Rename(ctx context.Context, d *db.DB, tenantID, name string, by Actor) error {
	return updateTenant(ctx, d, tenantID, by, "tenant.update", func(q *tenantsql.Queries, old tenantState) (any, error) {
		if err := q.RenameTenant(ctx, tenantsql.RenameTenantParams{Name: name, ID: tenantID}); err != nil {
			return nil, err
		}
		return renamePayload{Field: "name"}, nil
	})
}

// SetStatus sospende («suspended») o riattiva («active») un'organizzazione. Eventi tenant.suspend e
// tenant.reactivate nell'audit del tenant. Non cambia i dati: solo chi può entrare.
func SetStatus(ctx context.Context, d *db.DB, tenantID, status string, by Actor) error {
	action := "tenant.reactivate"
	if status == "suspended" {
		action = "tenant.suspend"
	} else if status != "active" {
		return fmt.Errorf("stato non valido %q", status)
	}
	return updateTenant(ctx, d, tenantID, by, action, func(q *tenantsql.Queries, old tenantState) (any, error) {
		if err := q.SetTenantStatus(ctx, tenantsql.SetTenantStatusParams{Status: status, ID: tenantID}); err != nil {
			return nil, err
		}
		return statusPayload{From: old.Status, To: status}, nil
	})
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// updateTenant legge la riga con il ruolo proprietario, applica la modifica e scrive l'audit
// nella stessa transazione, legata al tenant (RLS e catena di audit del tenant).
func updateTenant(ctx context.Context, d *db.DB, tenantID string, by Actor, action string,
	apply func(q *tenantsql.Queries, old tenantState) (any, error)) error {
	if !uuidRe.MatchString(tenantID) {
		return ErrNotFound
	}
	return pgx.BeginFunc(ctx, d.Owner, func(tx pgx.Tx) error {
		q := tenantsql.New(tx)
		current, err := q.LockTenant(ctx, tenantID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		payload, err := apply(q, tenantState{Name: current.Name, Status: current.Status})
		if err != nil {
			return err
		}
		if err := bindTenant(ctx, tx, tenantID); err != nil {
			return err
		}
		return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "tenant", EntityID: tenantID,
			ActorAccountID: by.AccountID, ActorMemberID: by.MemberID}, payload)
	})
}

// OpenTenant è un'organizzazione attiva dell'istanza, per il selettore del superamministratore.
type OpenTenant struct {
	TenantID string `json:"tenant_id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
}

// ActiveTenants elenca le organizzazioni attive dell'istanza (per nome). Le sospese restano fuori:
// non ci entra nessuno, nemmeno il superamministratore, finché non le riattiva.
func ActiveTenants(ctx context.Context, d *db.DB) ([]OpenTenant, error) {
	rows, err := tenantsql.New(d.Owner).ActiveTenants(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]OpenTenant, len(rows))
	for i, r := range rows {
		out[i] = OpenTenant{TenantID: r.ID, Slug: r.Slug, Name: r.Name}
	}
	return out, nil
}

// ErrNotPlatformAdmin: l'account non è superamministratore dell'istanza.
var ErrNotPlatformAdmin = errors.New("riservato al superamministratore dell'istanza")

// ErrSuspended: l'organizzazione è sospesa o in chiusura.
var ErrSuspended = errors.New("organizzazione sospesa")

// JoinAsPlatformAdmin fa entrare d'ufficio il superamministratore in un'organizzazione: chi
// amministra l'istanza amministra anche ogni organizzazione («l'amministratore può tutto»).
// Se non ne fa parte diventa membro, nel gruppo di tutti, con il ruolo di amministratore; se ne fa
// parte ma è sospeso, invitato, scaduto o senza quel ruolo, viene rimesso in regola. Ogni
// cambiamento finisce nell'audit dell'organizzazione (tenant.platform_admin_join, by_admin: true),
// così chi la amministra vede chi è entrato e quando. Se non c'è niente da cambiare non scrive nulla.
func JoinAsPlatformAdmin(ctx context.Context, d *db.DB, tenantID, accountID string) (memberID string, err error) {
	if !uuidRe.MatchString(tenantID) {
		return "", ErrNotFound
	}
	err = pgx.BeginFunc(ctx, d.Owner, func(tx pgx.Tx) error {
		q := tenantsql.New(tx)
		acc, err := q.AccountPlatformInfo(ctx, accountID)
		if err != nil {
			return err
		}
		if !acc.IsPlatformAdmin {
			return ErrNotPlatformAdmin
		}
		status, err := q.ShareLockTenantStatus(ctx, tenantID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "active" {
			return ErrSuspended
		}
		if err := bindTenant(ctx, tx, tenantID); err != nil {
			return err
		}
		name := acc.DisplayName
		if name == "" {
			name = acc.Email
		}
		changes := []string{}
		if memberID, changes, err = ensureAdminMember(ctx, q, tenantID, accountID, acc.Email, name, changes); err != nil {
			return err
		}
		if changes, err = ensureTenantAdminRole(ctx, q, tenantID, memberID, changes); err != nil {
			return err
		}
		if len(changes) == 0 {
			return nil
		}
		return audit.AppendPayload(ctx, tx, audit.Event{Action: "tenant.platform_admin_join", EntityType: "member", EntityID: memberID,
			ActorAccountID: accountID, ActorMemberID: memberID}, platformAdminJoinPayload{ByAdmin: true, PlatformAdmin: true, Changes: changes})
	})
	return memberID, err
}

// ensureAdminMember fa del superamministratore un membro attivo e standard dell'organizzazione: lo crea
// nel gruppo di tutti, o lo rimette in regola se era sospeso, invitato o scaduto.
func ensureAdminMember(ctx context.Context, q *tenantsql.Queries, tenantID, accountID, email, name string, changes []string) (string, []string, error) {
	member, err := q.MemberOfAccount(ctx, accountID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		memberID := db.NewID()
		if err := q.InsertAdminMember(ctx, tenantsql.InsertAdminMemberParams{TenantID: tenantID, ID: memberID, AccountID: accountID, DisplayName: name, Email: email}); err != nil {
			return "", changes, err
		}
		if err := q.AddToAllMembersGroup(ctx, tenantsql.AddToAllMembersGroupParams{MemberID: memberID, TenantID: tenantID}); err != nil {
			return "", changes, err
		}
		return memberID, append(changes, "member"), nil
	case err != nil:
		return "", changes, err
	}
	// Le persone di un fornitore hanno il loro perimetro: il superamministratore no.
	if member.Status != "active" || member.MemberType != "standard" || member.Expired {
		if err := q.ReactivateMember(ctx, member.ID); err != nil {
			return "", changes, err
		}
		changes = append(changes, "reactivated")
	}
	return member.ID, changes, nil
}

// ensureTenantAdminRole dà al membro il ruolo di amministratore se non lo ha già in corso di validità.
func ensureTenantAdminRole(ctx context.Context, q *tenantsql.Queries, tenantID, memberID string, changes []string) ([]string, error) {
	roleID, err := q.AdminRoleID(ctx)
	if err != nil {
		return changes, fmt.Errorf("ruolo di amministratore: %w", err)
	}
	hasRole, err := q.HasActiveAdminAssignment(ctx, tenantsql.HasActiveAdminAssignmentParams{MemberID: memberID, RoleID: roleID})
	if err != nil {
		return changes, err
	}
	if hasRole {
		return changes, nil
	}
	if err := q.InsertAdminAssignment(ctx, tenantsql.InsertAdminAssignmentParams{TenantID: tenantID, ID: db.NewID(), RoleID: roleID, MemberID: memberID}); err != nil {
		return changes, err
	}
	return append(changes, "tenant_admin"), nil
}

// tenantState è lo stato della riga letta prima di una modifica.
type tenantState struct{ Name, Status string }

type renamePayload struct {
	Field string `json:"field"`
}

type statusPayload struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type platformAdminJoinPayload struct {
	ByAdmin       bool     `json:"by_admin"`
	PlatformAdmin bool     `json:"platform_admin"`
	Changes       []string `json:"changes"`
}
