package access

import (
	"cmp"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"regia/internal/engine"
	"regia/internal/modules/access/internal/accesssql"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Conti delle applicazioni del catalogo: l'elenco dei conti e dei ruoli che l'applicazione
// conosce, importato da CSV o dall'API. Ogni import è una fotografia: in modalità «full» chi non
// c'è più risulta rimosso. Lo storico (app_account_events) dice all'auditor che cosa è comparso,
// sparito o cambiato a ogni import, e quando una revoca richiesta è stata verificata.

const maxAccounts = 50000

// AccountIn è un conto da importare.
type AccountIn struct {
	Account     string     `json:"account"`
	Email       string     `json:"email"`
	Name        string     `json:"name"`
	Roles       []string   `json:"roles"`
	Privileged  bool       `json:"privileged"`
	LastLoginAt *time.Time `json:"last_login_at"`
}

// ImportInput è un import: modalità full (predefinita) o delta (solo aggiunte e modifiche).
type ImportInput struct {
	Mode     string      `json:"mode"`
	Accounts []AccountIn `json:"accounts"`
}

// RowError è una riga del CSV scartata.
type RowError struct {
	Row  int    `json:"row"`
	Code string `json:"code"`
}

// ImportResult è l'esito di un import.
type ImportResult struct {
	ImportID  string     `json:"import_id"`
	Added     int        `json:"added"`
	Removed   int        `json:"removed"`
	Changed   int        `json:"changed"`
	Unchanged int        `json:"unchanged"`
	Unmatched int        `json:"unmatched"`
	Verified  int        `json:"verified"`
	Errors    []RowError `json:"errors"`
}

var headerAliases = map[string]string{
	"account": "account", "conto": "account", "utente": "account", "user": "account", "username": "account", "user_name": "account",
	"login": "account", "id": "account", "userid": "account", "user_id": "account",
	"email": "email", "e-mail": "email", "mail": "email", "posta": "email",
	"nome": "name", "name": "name", "display_name": "name", "nominativo": "name", "full_name": "name",
	"ruoli": "roles", "ruolo": "roles", "roles": "roles", "role": "roles", "profili": "roles", "profilo": "roles", "groups": "roles",
	"privilegiato": "privileged", "privileged": "privileged", "admin": "privileged", "amministratore": "privileged",
	"ultimo_accesso": "last_login", "ultimo accesso": "last_login", "last_login": "last_login", "last_login_at": "last_login", "lastlogin": "last_login",
}

// ParseCSV legge il CSV dei conti: intestazione obbligatoria (italiano o inglese), separatore
// «;» o «,», ruoli separati da «;» o «|» nella loro cella. Le righe scartate tornano con il motivo.
func ParseCSV(r io.Reader) ([]AccountIn, []RowError, error) {
	cr, col, err := openCSV(r)
	if err != nil {
		return nil, nil, err
	}
	get := func(rec []string, k string) string {
		if i, ok := col[k]; ok && i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}
	out := []AccountIn{}
	errs := []RowError{}
	row := 1
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		row++
		if err != nil {
			errs = append(errs, RowError{Row: row, Code: "csv_syntax"})
			continue
		}
		if strings.TrimSpace(strings.Join(rec, "")) == "" {
			continue
		}
		in, code := csvAccount(rec, get, cr.Comma)
		if code != "" {
			errs = append(errs, RowError{Row: row, Code: code})
			continue
		}
		out = append(out, in)
		if len(out) > maxAccounts {
			return nil, nil, invalid("validation.access.too_many_accounts", "file", "al massimo 50.000 conti per import")
		}
	}
	return out, errs, nil
}

// openCSV legge il file, sceglie il separatore dalla prima riga e mappa le colonne dell'intestazione sui nomi interni.
func openCSV(r io.Reader) (*csv.Reader, map[string]int, error) {
	data, err := io.ReadAll(io.LimitReader(r, 20<<20))
	if err != nil {
		return nil, nil, err
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	if !utf8.ValidString(text) {
		return nil, nil, invalid("validation.access.csv_encoding", "file", "il file deve essere in UTF-8")
	}
	first, _, _ := strings.Cut(text, "\n")
	cr := csv.NewReader(strings.NewReader(text))
	cr.Comma = ','
	if strings.Count(first, ";") > strings.Count(first, ",") {
		cr.Comma = ';'
	}
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	head, err := cr.Read()
	if err != nil {
		return nil, nil, invalid("validation.access.csv_header", "file", "manca l'intestazione del CSV")
	}
	col := map[string]int{}
	for i, h := range head {
		if k, ok := headerAliases[strings.ToLower(strings.TrimSpace(h))]; ok {
			if _, dup := col[k]; !dup {
				col[k] = i
			}
		}
	}
	if _, ok := col["account"]; !ok {
		if _, ok := col["email"]; !ok {
			return nil, nil, invalid("validation.access.csv_header", "file", "serve una colonna con il conto (account, utente) o l'email")
		}
	}
	return cr, col, nil
}

// csvAccount legge un conto da una riga del CSV; se la riga va scartata restituisce il codice del motivo.
func csvAccount(rec []string, get func([]string, string) string, comma rune) (AccountIn, string) {
	in := AccountIn{Account: get(rec, "account"), Email: get(rec, "email"), Name: get(rec, "name"),
		Privileged: truthy(get(rec, "privileged"))}
	if in.Account == "" {
		in.Account = in.Email
	}
	if in.Account == "" {
		return in, "account_missing"
	}
	for _, r := range strings.FieldsFunc(get(rec, "roles"), func(c rune) bool { return c == ';' || c == '|' || (comma == ';' && c == ',') }) {
		if r = strings.TrimSpace(r); r != "" {
			in.Roles = append(in.Roles, r)
		}
	}
	if v := get(rec, "last_login"); v != "" {
		t, ok := parseWhen(v)
		if !ok {
			return in, "last_login_invalid"
		}
		in.LastLoginAt = &t
	}
	return in, ""
}

func truthy(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "x", "si", "sì", "yes", "y", "true", "vero", "s":
		return true
	}
	return false
}

func parseWhen(v string) (time.Time, bool) {
	for _, f := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04", time.DateOnly, "02/01/2006 15:04", "02/01/2006"} {
		if t, err := time.Parse(f, v); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// canSeeApp: chi gestisce o audita le revisioni, oppure il responsabile del team owner.
func canSeeApp(ctx context.Context, tx pgx.Tx, a engine.Actor, appID string) (bool, error) {
	if canAudit(a) || a.Has(rbac.AccessImport) {
		return true, nil
	}
	return accesssql.New(tx).IsAppOwnerManager(ctx, accesssql.IsAppOwnerManagerParams{AppID: appID, Viewer: sqlval.OptionalString(a.MemberID)})
}

type existing struct {
	id, key, email, name, status string
	roles                        []string
	privileged                   bool
	last                         *time.Time
	member                       *string
}

// checkImportInput controlla modalità e dimensione dell'import e ne normalizza modalità e origine.
func checkImportInput(in *ImportInput, source string) (string, error) {
	if in.Mode == "" {
		in.Mode = "full"
	}
	if in.Mode != "full" && in.Mode != "delta" {
		return source, invalid("validation.access.import_mode", "mode", "modalità: full o delta")
	}
	if source != "csv" && source != "api" {
		source = "api"
	}
	if len(in.Accounts) > maxAccounts {
		return source, invalid("validation.access.too_many_accounts", "accounts", "al massimo 50.000 conti per import")
	}
	return source, nil
}

// verifyRevocations verifica le revoche richieste il cui conto non c'è più o non ha più quel ruolo, e ne registra gli eventi.
func verifyRevocations(ctx context.Context, tx pgx.Tx, q *accesssql.Queries, appID, importID string, actor *string) (int, error) {
	verified, err := q.VerifyRequestedRevocations(ctx, accesssql.VerifyRequestedRevocationsParams{AppID: appID, ActorMemberID: actor})
	if err != nil {
		return 0, err
	}
	verifiedEvents := make([]accesssql.InsertAccountEventParams, 0, len(verified))
	for _, v := range verified {
		verifiedEvents = append(verifiedEvents, accesssql.InsertAccountEventParams{ApplicationID: appID, AccountID: &v.AccountID, AccountKey: v.AccountKey,
			ImportID: &importID, ItemID: &v.ItemID, Event: "revoke_verified", Roles: rolesOf(v.AppRole), ActorMemberID: actor})
	}
	if err := insertAccountEvents(ctx, tx, verifiedEvents); err != nil {
		return 0, err
	}
	return len(verified), nil
}

// ImportAccounts importa i conti di un'applicazione e verifica le revoche richieste.
func (s *Service) ImportAccounts(ctx context.Context, tx pgx.Tx, a engine.Actor, appRef, source string, in ImportInput) (*ImportResult, error) {
	if !canManage(a) && !a.Has(rbac.AccessImport) {
		return nil, engine.ErrForbidden
	}
	source, err := checkImportInput(&in, source)
	if err != nil {
		return nil, err
	}
	app, err := resolveApp(ctx, tx, appRef)
	if err != nil {
		return nil, err
	}
	if in.Mode == "full" && len(in.Accounts) == 0 {
		return nil, invalid("validation.access.import_empty", "accounts", "un import completo vuoto toglierebbe tutti i conti: usa la modalità delta o controlla il file")
	}
	incoming, order, err := mergeIncoming(in.Accounts)
	if err != nil {
		return nil, err
	}
	have, err := knownAccounts(ctx, tx, app.ID)
	if err != nil {
		return nil, err
	}
	members, err := membersByEmail(ctx, tx, incoming, order)
	if err != nil {
		return nil, err
	}
	importID := db.NewID()
	q := accesssql.New(tx)
	actor := sqlval.OptionalString(a.MemberID)
	if err := q.InsertAccountImport(ctx, accesssql.InsertAccountImportParams{ID: importID, ApplicationID: app.ID, Source: source,
		Mode: in.Mode, ActorMemberID: actor}); err != nil {
		return nil, err
	}
	res := &ImportResult{ImportID: importID, Errors: []RowError{}}
	w := &accountWrites{app: app.ID, importID: importID, actor: actor}
	for _, k := range order {
		w.merge(incoming[k], have[k], members, res)
	}
	if in.Mode == "full" {
		w.removeMissing(have, incoming, res)
	}
	if err := w.send(ctx, q); err != nil {
		return nil, err
	}
	if err := insertAccountEvents(ctx, tx, w.events); err != nil {
		return nil, err
	}
	verified, err := verifyRevocations(ctx, tx, q, app.ID, importID, actor)
	if err != nil {
		return nil, err
	}
	res.Verified = verified
	counts := ImportCounts{Added: res.Added, Removed: res.Removed, Changed: res.Changed, Unchanged: res.Unchanged,
		Unmatched: res.Unmatched, Verified: res.Verified, Total: len(order)}
	raw, err := json.Marshal(counts)
	if err != nil {
		return nil, err
	}
	if err := q.SetImportCounts(ctx, accesssql.SetImportCountsParams{ID: importID, Counts: raw}); err != nil {
		return nil, err
	}
	if err := auditAppend(ctx, tx, a, "access.accounts.import", "application", app.ID,
		accountsImportedPayload{Import: importID, Source: source, Mode: in.Mode, Counts: counts}); err != nil {
		return nil, err
	}
	return res, nil
}

func diff(a, b []string) []string {
	out := []string{}
	for _, x := range b {
		if !slices.Contains(a, x) {
			out = append(out, x)
		}
	}
	return out
}

func sameStr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// Account è un conto di un'applicazione.
type Account struct {
	ID           string     `json:"id"`
	Key          string     `json:"account"`
	Email        string     `json:"email"`
	Name         string     `json:"name"`
	Roles        []string   `json:"roles"`
	Privileged   bool       `json:"privileged"`
	LastLoginAt  *time.Time `json:"last_login_at"`
	Member       *Person    `json:"member"`
	MemberStatus string     `json:"member_status"` // active | invited | suspended | none
	Status       string     `json:"status"`
	FirstSeenAt  time.Time  `json:"first_seen_at"`
	LastSeenAt   time.Time  `json:"last_seen_at"`
	RemovedAt    *time.Time `json:"removed_at"`
	Dormant      bool       `json:"dormant"`
	Requested    int        `json:"revocations_requested"`
}

// Import è un import passato.
type Import struct {
	ID        string       `json:"id"`
	Source    string       `json:"source"`
	Mode      string       `json:"mode"`
	Actor     *Person      `json:"actor"`
	Counts    ImportCounts `json:"counts"`
	CreatedAt time.Time    `json:"created_at"`
}

// AccountsView è la scheda dei conti di un'applicazione.
type AccountsView struct {
	App      App       `json:"application"`
	Owner    *Person   `json:"owner"`
	Accounts []Account `json:"accounts"`
	// Total: i conti che passano i filtri, non solo quelli della pagina.
	Total     int      `json:"total"`
	Imports   []Import `json:"imports"`
	CanImport bool     `json:"can_import"`
}

// AccountFilter restringe e ordina i conti di un'applicazione; un campo vuoto non filtra.
type AccountFilter struct {
	Status string // active (se vuoto), removed, all
	Q      string // nome, conto, email, ruolo o persona di Regia
	Signal string // privileged, suspended, unmatched, dormant, requested
	Sort   string // name (se vuoto), last_login, removed
	Desc   bool
	Limit  int
	Offset int
}

// params valida il filtro e lo traduce per la query.
func (f AccountFilter) params(appID string, now time.Time) (accesssql.ListAppAccountsParams, error) {
	dormant := now.Add(-dormantDays * 24 * time.Hour)
	arg := accesssql.ListAppAccountsParams{AppID: appID, Status: cmp.Or(f.Status, "active"), Search: strings.TrimSpace(f.Q), Signal: f.Signal,
		DormantBefore: pgtype.Timestamptz{Time: dormant, Valid: true}, Sort: cmp.Or(f.Sort, "name"), Descending: f.Desc,
		RowLimit: int64(f.Limit), RowOffset: int64(f.Offset)}
	if arg.RowLimit < 1 || arg.RowLimit > maxAccounts {
		arg.RowLimit = maxAccounts
	}
	if !slices.Contains([]string{"", "privileged", "suspended", "unmatched", "dormant", "requested"}, arg.Signal) {
		return arg, engine.InvalidValue("signal", "segnale sconosciuto: %s", arg.Signal)
	}
	if !slices.Contains([]string{"name", "last_login", "removed"}, arg.Sort) {
		return arg, engine.InvalidValue("sort", "ordinamento sconosciuto: %s", arg.Sort)
	}
	return arg, nil
}

// Accounts restituisce i conti di un'applicazione che passano il filtro, una pagina alla volta.
func (s *Service) Accounts(ctx context.Context, tx pgx.Tx, a engine.Actor, appRef string, f AccountFilter) (*AccountsView, error) {
	app, err := resolveApp(ctx, tx, appRef)
	if err != nil {
		return nil, err
	}
	if ok, err := canSeeApp(ctx, tx, a, app.ID); err != nil || !ok {
		return nil, errors.Join(err, engine.ErrNotFound)
	}
	v := &AccountsView{App: *app, Accounts: []Account{}, Imports: []Import{}, CanImport: canManage(a) || a.Has(rbac.AccessImport)}
	q := accesssql.New(tx)
	// Senza un responsabile del team (o se la lettura fallisce) la scheda non indica un referente.
	if owner, err := q.AppOwnerPerson(ctx, app.ID); err == nil {
		v.Owner = &Person{ID: owner.ID, Name: owner.DisplayName}
	}
	now := s.Now()
	arg, err := f.params(app.ID, now)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListAppAccounts(ctx, arg)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 && arg.RowOffset > 0 {
		// Una pagina oltre la fine non ha righe, ma il totale va detto lo stesso: lo porta la prima.
		arg.RowOffset, arg.RowLimit = 0, 1
		first, err := q.ListAppAccounts(ctx, arg)
		if err != nil {
			return nil, err
		}
		if len(first) > 0 {
			v.Total = int(first[0].Total)
		}
	}
	for _, r := range rows {
		v.Total = int(r.Total)
		ac := Account{ID: r.ID, Key: r.AccountKey, Email: r.Email, Name: r.DisplayName, Roles: r.Roles, Privileged: r.Privileged,
			LastLoginAt: r.LastLoginAt, Member: person(r.MemberID, r.MemberName), MemberStatus: r.MemberStatus, Status: r.Status,
			FirstSeenAt: r.FirstSeenAt, LastSeenAt: r.LastSeenAt, RemovedAt: r.RemovedAt, Requested: int(r.Requested)}
		ac.Dormant = ac.LastLoginAt != nil && now.Sub(*ac.LastLoginAt) > dormantDays*24*time.Hour
		if ac.Roles == nil {
			ac.Roles = []string{}
		}
		v.Accounts = append(v.Accounts, ac)
	}
	imports, err := q.ListAppImports(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	for _, r := range imports {
		im := Import{ID: r.ID, Source: r.Source, Mode: r.Mode, Actor: person(r.ActorMemberID, r.ActorName), CreatedAt: r.CreatedAt}
		if err := jsonUnmarshal(r.Counts, &im.Counts); err != nil {
			return nil, err
		}
		v.Imports = append(v.Imports, im)
	}
	return v, nil
}

// AccountEvent è una riga dello storico dei conti.
type AccountEvent struct {
	ID        string    `json:"id"`
	Account   string    `json:"account"`
	Event     string    `json:"event"`
	Roles     []string  `json:"roles"`
	Actor     *Person   `json:"actor"`
	Note      string    `json:"note"`
	Campaign  *int      `json:"campaign_number"`
	CreatedAt time.Time `json:"created_at"`
}

// History è lo storico dei conti di un'applicazione, dal più recente.
func (s *Service) History(ctx context.Context, tx pgx.Tx, a engine.Actor, appRef string) ([]AccountEvent, error) {
	app, err := resolveApp(ctx, tx, appRef)
	if err != nil {
		return nil, err
	}
	if ok, err := canSeeApp(ctx, tx, a, app.ID); err != nil || !ok {
		return nil, errors.Join(err, engine.ErrNotFound)
	}
	rows, err := accesssql.New(tx).ListAppAccountEvents(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	out := make([]AccountEvent, 0, len(rows))
	for _, r := range rows {
		ev := AccountEvent{ID: r.ID, Account: r.AccountKey, Event: r.Event, Roles: r.Roles, Actor: person(r.ActorMemberID, r.ActorName),
			Note: r.Note, CreatedAt: r.CreatedAt}
		if r.CampaignNumber != nil {
			n := int(*r.CampaignNumber)
			ev.Campaign = &n
		}
		out = append(out, ev)
	}
	return out, nil
}

// AppSummary è un'applicazione con i suoi conti, per l'elenco «Accessi alle applicazioni».
type AppSummary struct {
	App
	Owner      *Person    `json:"owner"`
	Accounts   int        `json:"accounts"`
	Unmatched  int        `json:"unmatched"`
	Suspended  int        `json:"suspended"`
	Privileged int        `json:"privileged"`
	Requested  int        `json:"revocations_requested"`
	LastImport *time.Time `json:"last_import_at"`
	LastReview *time.Time `json:"last_review_at"`
}

// Applications elenca le applicazioni del catalogo con i conti: tutte a chi gestisce o audita,
// quelle del proprio team a un responsabile.
func (s *Service) Applications(ctx context.Context, tx pgx.Tx, a engine.Actor) ([]AppSummary, error) {
	rows, err := accesssql.New(tx).ListApplications(ctx, accesssql.ListApplicationsParams{SeeAll: canAudit(a) || a.Has(rbac.AccessImport),
		Viewer: sqlval.OptionalString(a.MemberID)})
	if err != nil {
		return nil, err
	}
	out := make([]AppSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, AppSummary{App: App{ID: r.ID, Key: sqlval.Deref(r.Ref), Title: r.Title, Code: r.Code}, Owner: person(r.OwnerID, r.OwnerName),
			Accounts: int(r.Accounts), Unmatched: int(r.Unmatched), Suspended: int(r.Suspended), Privileged: int(r.Privileged),
			Requested: int(r.Requested), LastImport: r.LastImportAt, LastReview: r.LastReviewAt})
	}
	return out, nil
}
