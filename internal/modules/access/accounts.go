package access

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
		in := AccountIn{Account: get(rec, "account"), Email: get(rec, "email"), Name: get(rec, "name"),
			Privileged: truthy(get(rec, "privileged"))}
		if in.Account == "" {
			in.Account = in.Email
		}
		if in.Account == "" {
			errs = append(errs, RowError{Row: row, Code: "account_missing"})
			continue
		}
		for _, r := range strings.FieldsFunc(get(rec, "roles"), func(c rune) bool { return c == ';' || c == '|' || (cr.Comma == ';' && c == ',') }) {
			if r = strings.TrimSpace(r); r != "" {
				in.Roles = append(in.Roles, r)
			}
		}
		if v := get(rec, "last_login"); v != "" {
			t, ok := parseWhen(v)
			if !ok {
				errs = append(errs, RowError{Row: row, Code: "last_login_invalid"})
				continue
			}
			in.LastLoginAt = &t
		}
		out = append(out, in)
		if len(out) > maxAccounts {
			return nil, nil, invalid("validation.access.too_many_accounts", "file", "al massimo 50.000 conti per import")
		}
	}
	return out, errs, nil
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
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from ext_application x join org_units t on t.tenant_id = x.tenant_id and t.id = x.owner_team_id
		where x.element_id = $1 and t.manager_id = $2::uuid)`, appID, sqlval.Nullable(a.MemberID)).Scan(&ok)
	return ok, err
}

type existing struct {
	id, key, email, name, status string
	roles                        []string
	privileged                   bool
	last                         *time.Time
	member                       *string
}

// ImportAccounts importa i conti di un'applicazione e verifica le revoche richieste.
func (s *Service) ImportAccounts(ctx context.Context, tx pgx.Tx, a engine.Actor, appRef, source string, in ImportInput) (*ImportResult, error) {
	if !canManage(a) && !a.Has(rbac.AccessImport) {
		return nil, engine.ErrForbidden
	}
	if in.Mode == "" {
		in.Mode = "full"
	}
	if in.Mode != "full" && in.Mode != "delta" {
		return nil, invalid("validation.access.import_mode", "mode", "modalità: full o delta")
	}
	if source != "csv" && source != "api" {
		source = "api"
	}
	if len(in.Accounts) > maxAccounts {
		return nil, invalid("validation.access.too_many_accounts", "accounts", "al massimo 50.000 conti per import")
	}
	app, err := resolveApp(ctx, tx, appRef)
	if err != nil {
		return nil, err
	}
	if in.Mode == "full" && len(in.Accounts) == 0 {
		return nil, invalid("validation.access.import_empty", "accounts", "un import completo vuoto toglierebbe tutti i conti: usa la modalità delta o controlla il file")
	}
	// Righe ripetute: un conto solo, con i ruoli uniti.
	incoming := map[string]*AccountIn{}
	order := []string{}
	for i := range in.Accounts {
		x := in.Accounts[i]
		x.Account = strings.TrimSpace(x.Account)
		x.Email = strings.ToLower(strings.TrimSpace(x.Email))
		x.Name = strings.Join(strings.Fields(x.Name), " ")
		if x.Account == "" {
			x.Account = x.Email
		}
		if x.Account == "" || len(x.Account) > 300 || len(x.Email) > 320 || len(x.Name) > 300 {
			return nil, &engine.ValidationError{Code: "validation.access.account_invalid", Field: "accounts",
				Msg: "conto senza identificativo o con campi troppo lunghi", Params: map[string]any{"row": i + 1}}
		}
		roles := []string{}
		for _, r := range x.Roles {
			if r = strings.TrimSpace(r); r != "" && len(r) <= 200 && !slices.Contains(roles, r) {
				roles = append(roles, r)
			}
		}
		k := strings.ToLower(x.Account)
		if prev, ok := incoming[k]; ok {
			for _, r := range roles {
				if !slices.Contains(prev.Roles, r) {
					prev.Roles = append(prev.Roles, r)
				}
			}
			prev.Privileged = prev.Privileged || x.Privileged
			continue
		}
		x.Roles = roles
		incoming[k] = &x
		order = append(order, k)
	}
	// Conti già noti.
	rows, err := tx.Query(ctx, `select id::text, account_key, email, display_name, status, roles, privileged, last_login_at, member_id::text
		from app_accounts where application_id = $1 for update`, app.ID)
	if err != nil {
		return nil, err
	}
	have := map[string]*existing{}
	var e existing
	if _, err := pgx.ForEachRow(rows, []any{&e.id, &e.key, &e.email, &e.name, &e.status, &e.roles, &e.privileged, &e.last, &e.member}, func() error {
		x := e
		have[strings.ToLower(e.key)] = &x
		return nil
	}); err != nil {
		return nil, err
	}
	// Membri di Regia per email.
	emails := []string{}
	for _, k := range order {
		if em := incoming[k].Email; em != "" {
			emails = append(emails, em)
		}
	}
	members := map[string]string{}
	if len(emails) > 0 {
		rows, err := tx.Query(ctx, `select lower(coalesce(nullif(m.email, ''), a.email)), m.id::text from members m left join accounts a on a.id = m.account_id
			where m.status <> 'anonymized' and lower(coalesce(nullif(m.email, ''), a.email)) = any($1::text[])`, emails)
		if err != nil {
			return nil, err
		}
		var em, id string
		if _, err := pgx.ForEachRow(rows, []any{&em, &id}, func() error { members[em] = id; return nil }); err != nil {
			return nil, err
		}
	}
	importID := db.NewID()
	if _, err := tx.Exec(ctx, `insert into app_account_imports (tenant_id, id, application_id, source, mode, actor_member_id)
		values (app_tenant(), $1, $2, $3, $4, $5)`, importID, app.ID, source, in.Mode, sqlval.Nullable(a.MemberID)); err != nil {
		return nil, err
	}
	res := &ImportResult{ImportID: importID, Errors: []RowError{}}
	b := &pgx.Batch{}
	event := func(accountID *string, key, ev string, roles []string) {
		if roles == nil {
			roles = []string{}
		}
		b.Queue(`insert into app_account_events (tenant_id, application_id, account_id, account_key, import_id, event, roles, actor_member_id)
			values (app_tenant(), $1, $2, $3, $4, $5, $6, $7)`, app.ID, accountID, key, importID, ev, roles, sqlval.Nullable(a.MemberID))
	}
	for _, k := range order {
		x := incoming[k]
		var member *string
		if id, ok := members[x.Email]; ok && x.Email != "" {
			member = &id
		} else {
			res.Unmatched++
		}
		cur, ok := have[k]
		if !ok {
			id := db.NewID()
			b.Queue(`insert into app_accounts (tenant_id, id, application_id, account_key, email, display_name, roles, privileged, last_login_at, member_id)
				values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9)`, id, app.ID, x.Account, x.Email, x.Name, x.Roles, x.Privileged, x.LastLoginAt, member)
			event(&id, x.Account, "added", x.Roles)
			res.Added++
			continue
		}
		added, removed := diff(cur.roles, x.Roles), diff(x.Roles, cur.roles)
		changed := cur.status != "active" || len(added) > 0 || len(removed) > 0 || cur.email != x.Email || cur.name != x.Name ||
			cur.privileged != x.Privileged || !sameStr(cur.member, member)
		id := cur.id
		b.Queue(`update app_accounts set account_key = $2, email = $3, display_name = $4, roles = $5, privileged = $6,
			last_login_at = coalesce($7, last_login_at), member_id = $8, status = 'active', removed_at = null, last_seen_at = now() where id = $1`,
			id, x.Account, x.Email, x.Name, x.Roles, x.Privileged, x.LastLoginAt, member)
		if cur.status != "active" {
			event(&id, x.Account, "reappeared", x.Roles)
		} else {
			if len(added) > 0 {
				event(&id, x.Account, "roles_added", added)
			}
			if len(removed) > 0 {
				event(&id, x.Account, "roles_removed", removed)
			}
		}
		if changed {
			res.Changed++
		} else {
			res.Unchanged++
		}
	}
	if in.Mode == "full" {
		for k, cur := range have {
			if _, ok := incoming[k]; ok || cur.status != "active" {
				continue
			}
			id := cur.id
			b.Queue(`update app_accounts set status = 'removed', removed_at = now() where id = $1`, id)
			event(&id, cur.key, "removed", cur.roles)
			res.Removed++
		}
	}
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return nil, err
	}
	// Revoche richieste: verificate se il conto non c'è più o non ha più quel ruolo.
	vrows, err := tx.Query(ctx, `update access_review_items i set outcome = 'app_verified', outcome_code = 'import', outcome_at = now(), outcome_by = $2::uuid
		from app_accounts x
		where i.outcome = 'app_requested' and i.application_id = $1 and x.id = i.account_id
		  and (x.status = 'removed' or (i.app_role <> '' and not (i.app_role = any(x.roles))))
		returning i.id::text, x.id::text, x.account_key, i.app_role`, app.ID, sqlval.Nullable(a.MemberID))
	if err != nil {
		return nil, err
	}
	type ver struct{ item, account, key, role string }
	var vs []ver
	var v ver
	if _, err := pgx.ForEachRow(vrows, []any{&v.item, &v.account, &v.key, &v.role}, func() error { vs = append(vs, v); return nil }); err != nil {
		return nil, err
	}
	for _, v := range vs {
		if _, err := tx.Exec(ctx, `insert into app_account_events (tenant_id, application_id, account_id, account_key, import_id, item_id, event, roles, actor_member_id)
			values (app_tenant(), $1, $2, $3, $4, $5, 'revoke_verified', $6, $7)`, app.ID, v.account, v.key, importID, v.item, rolesOf(v.role), sqlval.Nullable(a.MemberID)); err != nil {
			return nil, err
		}
	}
	res.Verified = len(vs)
	counts := map[string]int{"added": res.Added, "removed": res.Removed, "changed": res.Changed, "unchanged": res.Unchanged,
		"unmatched": res.Unmatched, "verified": res.Verified, "total": len(order)}
	if _, err := tx.Exec(ctx, `update app_account_imports set counts = $2 where id = $1`, importID, counts); err != nil {
		return nil, err
	}
	if err := auditAppend(ctx, tx, a, "access.accounts.import", "application", app.ID, map[string]any{"import": importID, "source": source,
		"mode": in.Mode, "counts": counts}); err != nil {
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
	ID        string         `json:"id"`
	Source    string         `json:"source"`
	Mode      string         `json:"mode"`
	Actor     *Person        `json:"actor"`
	Counts    map[string]int `json:"counts"`
	CreatedAt time.Time      `json:"created_at"`
}

// AccountsView è la scheda dei conti di un'applicazione.
type AccountsView struct {
	App       App       `json:"application"`
	Owner     *Person   `json:"owner"`
	Accounts  []Account `json:"accounts"`
	Imports   []Import  `json:"imports"`
	CanImport bool      `json:"can_import"`
}

// Accounts restituisce i conti di un'applicazione (status: active, removed, all).
func (s *Service) Accounts(ctx context.Context, tx pgx.Tx, a engine.Actor, appRef, status string) (*AccountsView, error) {
	app, err := resolveApp(ctx, tx, appRef)
	if err != nil {
		return nil, err
	}
	if ok, err := canSeeApp(ctx, tx, a, app.ID); err != nil || !ok {
		return nil, errors.Join(err, engine.ErrNotFound)
	}
	v := &AccountsView{App: *app, Accounts: []Account{}, Imports: []Import{}, CanImport: canManage(a) || a.Has(rbac.AccessImport)}
	var oid, oname *string
	_ = tx.QueryRow(ctx, `select m.id::text, m.display_name from ext_application x join org_units t on t.tenant_id = x.tenant_id and t.id = x.owner_team_id
		join members m on m.tenant_id = t.tenant_id and m.id = t.manager_id where x.element_id = $1`, app.ID).Scan(&oid, &oname)
	v.Owner = person(oid, oname)
	if status == "" {
		status = "active"
	}
	rows, err := tx.Query(ctx, `select x.id::text, x.account_key, x.email, x.display_name, x.roles, x.privileged, x.last_login_at,
		x.member_id::text, m.display_name, coalesce(m.status, 'none'), x.status, x.first_seen_at, x.last_seen_at, x.removed_at,
		(select count(*) from access_review_items i where i.account_id = x.id and i.outcome = 'app_requested')
		from app_accounts x left join members m on m.tenant_id = x.tenant_id and m.id = x.member_id
		where x.application_id = $1 and ($2 = 'all' or x.status = $2)
		order by lower(coalesce(nullif(x.display_name, ''), x.account_key)) limit 50000`, app.ID, status)
	if err != nil {
		return nil, err
	}
	now := s.Now()
	var ac Account
	var mid, mname *string
	if _, err := pgx.ForEachRow(rows, []any{&ac.ID, &ac.Key, &ac.Email, &ac.Name, &ac.Roles, &ac.Privileged, &ac.LastLoginAt, &mid, &mname,
		&ac.MemberStatus, &ac.Status, &ac.FirstSeenAt, &ac.LastSeenAt, &ac.RemovedAt, &ac.Requested}, func() error {
		ac.Member = person(mid, mname)
		ac.Dormant = ac.LastLoginAt != nil && now.Sub(*ac.LastLoginAt) > dormantDays*24*time.Hour
		if ac.Roles == nil {
			ac.Roles = []string{}
		}
		v.Accounts = append(v.Accounts, ac)
		return nil
	}); err != nil {
		return nil, err
	}
	irows, err := tx.Query(ctx, `select i.id::text, i.source, i.mode, i.actor_member_id::text, m.display_name, i.counts, i.created_at
		from app_account_imports i left join members m on m.tenant_id = i.tenant_id and m.id = i.actor_member_id
		where i.application_id = $1 order by i.created_at desc limit 20`, app.ID)
	if err != nil {
		return nil, err
	}
	var im Import
	if _, err := pgx.ForEachRow(irows, []any{&im.ID, &im.Source, &im.Mode, &mid, &mname, &im.Counts, &im.CreatedAt}, func() error {
		im.Actor = person(mid, mname)
		v.Imports = append(v.Imports, im)
		return nil
	}); err != nil {
		return nil, err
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
	rows, err := tx.Query(ctx, `select ev.id::text, ev.account_key, ev.event, ev.roles, ev.actor_member_id::text, m.display_name, ev.note, c.number, ev.created_at
		from app_account_events ev
		left join members m on m.tenant_id = ev.tenant_id and m.id = ev.actor_member_id
		left join access_review_items i on i.tenant_id = ev.tenant_id and i.id = ev.item_id
		left join access_campaigns c on c.tenant_id = i.tenant_id and c.id = i.campaign_id
		where ev.application_id = $1 order by ev.created_at desc, ev.id limit 2000`, app.ID)
	if err != nil {
		return nil, err
	}
	out := []AccountEvent{}
	var ev AccountEvent
	var mid, mname *string
	_, err = pgx.ForEachRow(rows, []any{&ev.ID, &ev.Account, &ev.Event, &ev.Roles, &mid, &mname, &ev.Note, &ev.Campaign, &ev.CreatedAt}, func() error {
		ev.Actor = person(mid, mname)
		out = append(out, ev)
		return nil
	})
	return out, err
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
	rows, err := tx.Query(ctx, `
		select e.id::text, e.ref, e.title, coalesce(x.code, ''), lm.id::text, lm.display_name,
		       (select count(*) from app_accounts c where c.application_id = e.id and c.status = 'active'),
		       (select count(*) from app_accounts c where c.application_id = e.id and c.status = 'active' and c.member_id is null),
		       (select count(*) from app_accounts c join members m on m.tenant_id = c.tenant_id and m.id = c.member_id
		         where c.application_id = e.id and c.status = 'active' and m.status = 'suspended'),
		       (select count(*) from app_accounts c where c.application_id = e.id and c.status = 'active' and c.privileged),
		       (select count(*) from access_review_items i where i.application_id = e.id and i.outcome = 'app_requested'),
		       (select max(created_at) from app_account_imports i where i.application_id = e.id),
		       (select max(c.closed_at) from access_campaigns c where c.kind = 'applications' and c.status = 'closed'
		         and c.scope->'applications' ? e.id::text)
		from elements e
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'application'
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		join ext_application x on x.tenant_id = e.tenant_id and x.element_id = e.id
		left join org_units tm on tm.tenant_id = x.tenant_id and tm.id = x.owner_team_id
		left join members lm on lm.tenant_id = tm.tenant_id and lm.id = tm.manager_id
		where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
		  and ($1 or tm.manager_id = $2::uuid)
		order by lower(e.title) limit 5000`, canAudit(a) || a.Has(rbac.AccessImport), sqlval.Nullable(a.MemberID))
	if err != nil {
		return nil, err
	}
	out := []AppSummary{}
	var x AppSummary
	var oid, oname *string
	_, err = pgx.ForEachRow(rows, []any{&x.ID, &x.Key, &x.Title, &x.Code, &oid, &oname, &x.Accounts, &x.Unmatched, &x.Suspended, &x.Privileged,
		&x.Requested, &x.LastImport, &x.LastReview}, func() error {
		x.Owner = person(oid, oname)
		out = append(out, x)
		return nil
	})
	return out, err
}
