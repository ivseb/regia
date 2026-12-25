// Package admin è l'amministrazione di persone e accessi di un tenant da interfaccia
// (Configurazione → Persone e accessi): membri, inviti, sospensioni, reimpostazione di
// password e MFA, ruoli personalizzati, gruppi, ruoli sugli oggetti e politica di
// sicurezza. Serve tenant.admin (lo controlla l'API).
//
// Regole comuni:
//   - tutto gira in db.InTenant, sotto RLS, e ogni modifica scrive nell'audit nella
//     stessa transazione (solo identificativi, mai dati personali in chiaro);
//   - l'ultimo amministratore non si può togliere: ogni modifica che può ridurre gli
//     amministratori ricontrolla, prima del commit, che ne resti almeno uno attivo;
//   - password e MFA sono dell'account, che può valere anche in altri tenant: un
//     amministratore di tenant li reimposta solo se l'account appartiene solo al suo tenant.
package admin

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/platform/admin/internal/membersql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
)

// Actor è l'amministratore che compie l'operazione.
type Actor struct {
	TenantID  string
	AccountID string
	MemberID  string
	SessionID string
	IP        netip.Addr
}

// ErrorParams sono i valori da mettere nel testo di un errore, tradotto da chi lo mostra.
type ErrorParams map[string]any

// Error è un errore da mostrare così com'è, con lo stato HTTP e un codice stabile.
type Error struct {
	Status int
	Code   string
	Field  string
	Msg    string
	// Params sono i valori variabili del messaggio, per la traduzione nel client.
	Params ErrorParams
}

// Error restituisce il messaggio da mostrare così com'è; stato, codice e campo servono all'API per la risposta.
func (e *Error) Error() string { return e.Msg }

func invalid(field, msg string) error {
	return &Error{Status: 422, Code: "validation", Field: field, Msg: msg}
}
func conflict(code, msg string) error { return &Error{Status: 409, Code: code, Msg: msg} }

// supplierNoRoles: una persona del fornitore non riceve ruoli né gruppi (migrazione 0231): vede
// solo le applicazioni affidate al suo fornitore.
func supplierNoRoles() error {
	return &Error{Status: 422, Code: "validation.supplier_no_roles", Field: "member_id",
		Msg: "una persona del fornitore non riceve ruoli né gruppi: vede solo le applicazioni affidate al suo fornitore"}
}

var (
	// ErrNotFound: la persona o l'oggetto non esiste nell'organizzazione (404).
	ErrNotFound = &Error{Status: 404, Code: "admin.not_found", Msg: "elemento inesistente"}
	// ErrLastAdmin: la modifica lascerebbe l'organizzazione senza amministratori attivi con un account. Si controlla prima del commit di ogni cambio che può ridurli (409).
	ErrLastAdmin = &Error{Status: 409, Code: "admin.last_admin",
		Msg: "operazione non consentita: l'organizzazione resterebbe senza amministratori attivi"}
	// ErrSharedAccount: l'account vale anche in altre organizzazioni o è di piattaforma, quindi password e MFA li reimposta solo un amministratore di piattaforma (409).
	ErrSharedAccount = &Error{Status: 409, Code: "admin.shared_account",
		Msg: "l'account vale anche in altre organizzazioni (o è un amministratore di piattaforma): password e MFA li può reimpostare solo un amministratore di piattaforma"}
	// ErrSelf: l'amministratore non può sospendere né revocare l'accesso a se stesso (409).
	ErrSelf = &Error{Status: 409, Code: "admin.self", Msg: "non puoi sospendere te stesso"}
)

// Options configura il servizio.
type Options struct {
	// PasswordOff: modalità solo SSO (niente password per i nuovi account).
	PasswordOff func() bool
	InviteTTL   time.Duration // default 7 giorni
	ResetTTL    time.Duration // default 24 ore
}

// Service è l'amministrazione di persone e accessi.
type Service struct {
	db   *db.DB
	opts Options
}

// New crea il servizio sul database d. Senza valori in o, gli inviti durano 7 giorni, i link di ripristino 24 ore e l'accesso con password resta attivo.
func New(d *db.DB, o Options) *Service {
	if o.InviteTTL == 0 {
		o.InviteTTL = 7 * 24 * time.Hour
	}
	if o.ResetTTL == 0 {
		o.ResetTTL = 24 * time.Hour
	}
	if o.PasswordOff == nil {
		o.PasswordOff = func() bool { return false }
	}
	return &Service{db: d, opts: o}
}

func (s *Service) tx(ctx context.Context, a Actor, fn func(pgx.Tx) error) error {
	return s.db.InTenant(ctx, a.TenantID, db.TenantOpts{}, fn)
}

func (s *Service) read(ctx context.Context, tenantID string, fn func(pgx.Tx) error) error {
	return s.db.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, fn)
}

func (a Actor) audit(ctx context.Context, tx pgx.Tx, action, entityType, entityID string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: entityID,
		ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP}, payload)
}

// ensureAdmin si chiama prima del commit di ogni modifica che può ridurre gli
// amministratori: ne deve restare almeno uno attivo, con un account.
func ensureAdmin(ctx context.Context, tx pgx.Tx) error {
	n, err := membersql.New(tx).CountActiveAdmins(ctx)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrLastAdmin
	}
	return nil
}

// closeSessions chiude le sessioni dell'account aperte su questo tenant (o senza tenant
// attivo): quelle su altri tenant restano, lì l'appartenenza è ancora valida.
func closeSessions(ctx context.Context, tx pgx.Tx, accountID string, all bool) (int64, error) {
	q := membersql.New(tx)
	if all {
		return q.CloseAllSessions(ctx, accountID)
	}
	return q.CloseTenantSessions(ctx, accountID)
}

func isUnique(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

func isFK(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23503"
}

func cleanName(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
