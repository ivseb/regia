package devsecops

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Triage riusabile: «ci riguarda?» prima di correggere.
//
// Una dichiarazione, nel linguaggio VEX, vale per una CVE su un pacchetto (o su tutti) e su
// un'applicazione (o su tutte). Si scrive una volta e vale per ogni finding che corrisponde,
// anche per quelli che arriveranno con i prossimi report. «Non ci riguarda» toglie i finding
// dal lavoro da fare (stadio not_affected) con il motivo standard; «ci riguarda» conferma che
// il triage è fatto. Ha sempre una scadenza: scaduta o revocata, i finding tornano da correggere
// da soli (applyStatements gira anche nel giro periodico).
//
// Chi la scrive: chi fa sicurezza (devsecops.vuln) su qualunque perimetro; il referente del
// team owner solo per un'applicazione del suo team. Il fornitore no: resta fuori dal perimetro.

// VEXJustifications sono i motivi standard di «non ci riguarda» (CISA, VEX minimum requirements).
var VEXJustifications = []string{"component_not_present", "vulnerable_code_not_present", "vulnerable_code_not_in_execute_path",
	"vulnerable_code_cannot_be_controlled_by_adversary", "inline_mitigations_already_exist"}

// VEXJustificationNames sono i motivi detti a parole, per il registro delle vulnerabilità.
var VEXJustificationNames = map[string]string{
	"component_not_present":                             "il componente non è presente",
	"vulnerable_code_not_present":                       "il codice vulnerabile non è presente",
	"vulnerable_code_not_in_execute_path":               "il codice vulnerabile non viene mai eseguito",
	"vulnerable_code_cannot_be_controlled_by_adversary": "il codice vulnerabile non è raggiungibile da un attaccante",
	"inline_mitigations_already_exist":                  "ci sono già difese che la neutralizzano",
}

// MaxStatementDays: una dichiarazione dura al massimo un anno, poi si rivede.
const MaxStatementDays = 366

var cveRe = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._:-]{2,99}$`)

// Statement è una dichiarazione di triage.
type Statement struct {
	ID            string     `json:"id"`
	Number        int        `json:"number"`
	Code          string     `json:"code"` // VEX-n
	CVE           string     `json:"cve"`
	Package       *string    `json:"package"`
	AppID         *string    `json:"application_id"`
	AppKey        *string    `json:"application_key"`
	App           *string    `json:"application"`
	Status        string     `json:"status"`
	Justification *string    `json:"justification"`
	Note          string     `json:"note"`
	Until         string     `json:"until"`
	CreatedBy     *string    `json:"created_by"`
	CreatedAt     time.Time  `json:"created_at"`
	RevokedAt     *time.Time `json:"revoked_at"`
	RevokedBy     *string    `json:"revoked_by"`
	RevokeNote    string     `json:"revoke_note"`
	// State: active, expired, revoked.
	State string `json:"state"`
	// Findings: quanti finding la seguono adesso.
	Findings int `json:"findings"`
	// CanRevoke: l'utente può revocarla.
	CanRevoke bool `json:"can_revoke"`
}

// StatementInput è una nuova dichiarazione. Application: chiave o id; vuota = tutte.
type StatementInput struct {
	CVE           string `json:"cve"`
	Package       string `json:"package"`
	Application   string `json:"application"`
	Status        string `json:"status"`
	Justification string `json:"justification"`
	Note          string `json:"note"`
	Until         string `json:"until"`
}

// StatementResult è la dichiarazione dopo la modifica, con quanti finding sono cambiati.
type StatementResult struct {
	Statement Statement `json:"statement"`
	Applied   int       `json:"applied"` // passati a «non ci riguarda»
	Ended     int       `json:"ended"`   // tornati da correggere
}

const statementCols = `st.id::text, st.number, st.cve, st.package, st.application_id::text, ae.ref, ae.title, st.status, st.justification, st.note,
	to_char(st.until, 'YYYY-MM-DD'), cm.display_name, st.created_at, st.revoked_at, rm.display_name, st.revoke_note,
	case when st.revoked_at is not null then 'revoked' when st.until < $1::date then 'expired' else 'active' end,
	(select count(*) from findings f where f.tenant_id = st.tenant_id and f.statement_id = st.id
	   and f.stage in ('open','taken','in_progress','not_affected'))::int,
	st.application_id::text`

const statementFrom = `
	from vuln_statements st
	left join elements ae on ae.tenant_id = st.tenant_id and ae.id = st.application_id
	left join members cm on cm.tenant_id = st.tenant_id and cm.id = st.created_by
	left join members rm on rm.tenant_id = st.tenant_id and rm.id = st.revoked_by`

func scanStatement(row pgx.Row) (Statement, string, error) {
	var st Statement
	var app *string
	err := row.Scan(&st.ID, &st.Number, &st.CVE, &st.Package, &st.AppID, &st.AppKey, &st.App, &st.Status, &st.Justification, &st.Note,
		&st.Until, &st.CreatedBy, &st.CreatedAt, &st.RevokedAt, &st.RevokedBy, &st.RevokeNote, &st.State, &st.Findings, &app)
	st.Code = fmt.Sprintf("VEX-%d", st.Number)
	if app != nil {
		return st, *app, err
	}
	return st, "", err
}

// ListStatements elenca le dichiarazioni (le più recenti prima). cve vuota = tutte; state:
// active, expired, revoked o vuoto.
func (s *Service) ListStatements(ctx context.Context, tx pgx.Tx, actor engine.Actor, cve, state string, page *HistoryPage, related bool) ([]Statement, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	args := []any{s.today()}
	where := " where true"
	order := " order by st.number desc,st.id"
	if c := strings.ToUpper(strings.TrimSpace(cve)); c != "" {
		args = append(args, c)
		if related {
			where += ` and (st.cve=$2 or st.cve in (select unnest(f.aliases) from findings f where f.cve=$2))`
			order = " order by st.revoked_at is not null,st.number desc,st.id"
		} else {
			where += " and st.cve = $2"
		}
	}
	switch state {
	case "active":
		where += " and st.revoked_at is null and st.until >= $1::date"
	case "expired":
		where += " and st.revoked_at is null and st.until < $1::date"
	case "revoked":
		where += " and st.revoked_at is not null"
	}
	if page != nil && page.Search != "" {
		args = append(args, page.Search)
		where += ` and strpos(lower(concat_ws(' ',st.cve,st.package,ae.title,ae.ref,'VEX-'||st.number)),lower($` + itoa(len(args)) + `::text))>0`
	}
	if err := page.count(ctx, tx, statementFrom+where+" and $1::date is not null", args...); err != nil {
		return nil, err
	}
	return s.statements(ctx, tx, actor, where+order+page.window(""), args...)
}

func (s *Service) statements(ctx context.Context, tx pgx.Tx, actor engine.Actor, tail string, args ...any) ([]Statement, error) {
	rows, err := tx.Query(ctx, "select "+statementCols+statementFrom+tail, args...)
	if err != nil {
		return nil, err
	}
	out := []Statement{}
	var apps []string
	for rows.Next() {
		st, app, err := scanStatement(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, st)
		apps = append(apps, app)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	led, err := ledApps(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].CanRevoke = out[i].State == "active" && (canSecure(actor) || (apps[i] != "" && slices.Contains(led, apps[i])))
	}
	return out, nil
}

// ledApps sono le applicazioni il cui team owner è guidato dall'attore: lì il referente
// dichiara da sé. Per chi fa sicurezza non serve (vale ovunque).
func ledApps(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]string, error) {
	if actor.MemberID == "" || canSecure(actor) {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select a.element_id::text from ext_application a
		join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id where t.manager_id = $1::uuid`, actor.MemberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// CreateStatement scrive una dichiarazione e la applica subito ai finding.
func (s *Service) CreateStatement(ctx context.Context, tx pgx.Tx, actor engine.Actor, in StatementInput) (*StatementResult, error) {
	if !canAct(actor) {
		return nil, engine.ErrForbidden
	}
	cve := strings.ToUpper(strings.TrimSpace(in.CVE))
	if cve == "" {
		return nil, engine.Required("cve", "indica la CVE")
	}
	if !cveRe.MatchString(cve) {
		return nil, engine.InvalidCode("validation.devsecops.vex_cve", "cve", "identificativo non valido (es. CVE-2024-3094 o GHSA-…)")
	}
	pkg := clip(in.Package, 300)
	status := strings.TrimSpace(in.Status)
	just := strings.TrimSpace(in.Justification)
	switch status {
	case "not_affected":
		if just == "" {
			return nil, engine.Required("justification", "scegli perché non ci riguarda")
		}
		if !slices.Contains(VEXJustifications, just) {
			return nil, engine.InvalidValue("justification", "motivo non valido")
		}
	case "affected":
		just = ""
	default:
		return nil, engine.InvalidValue("status", "scegli se ci riguarda o no")
	}
	note := clip(in.Note, 4000)
	if note == "" {
		return nil, engine.Required("note", "spiega come lo sai: è ciò che leggerà chi la rivede")
	}
	until, err := time.Parse(time.DateOnly, strings.TrimSpace(in.Until))
	if err != nil {
		return nil, engine.Required("until", "indica fino a quando vale (AAAA-MM-GG)")
	}
	today := s.today()
	if !until.After(today) {
		return nil, engine.InvalidCode("validation.devsecops.vex_until_past", "until", "la scadenza deve essere futura")
	}
	if until.After(today.AddDate(0, 0, MaxStatementDays)) {
		return nil, engine.InvalidCode("validation.devsecops.vex_too_long", "until", "una dichiarazione dura al massimo un anno, poi si rivede")
	}
	appID := ""
	if a := strings.TrimSpace(in.Application); a != "" {
		if err := tx.QueryRow(ctx, `select ae.id::text from elements ae join ext_application x on x.tenant_id = ae.tenant_id and x.element_id = ae.id
			where ae.id::text = $1 or ae.id = element_ref_id($1)`, a).Scan(&appID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, engine.InvalidCode("validation.devsecops.vex_application", "application", "applicazione inesistente")
			}
			return nil, err
		}
	}
	if err := s.mayDeclare(ctx, tx, actor, appID); err != nil {
		return nil, err
	}
	if err := lock(ctx, tx, "dso/vex"); err != nil {
		return nil, err
	}
	var number int
	if err := tx.QueryRow(ctx, "select coalesce(max(number), 0) + 1 from vuln_statements").Scan(&number); err != nil {
		return nil, err
	}
	id := db.NewID()
	if _, err := tx.Exec(ctx, `insert into vuln_statements (tenant_id, id, number, cve, package, application_id, status, justification, note, until, created_by, created_at)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		id, number, cve, sqlval.NullableTrim(pkg), sqlval.NullableTrim(appID), status, sqlval.NullableTrim(just), note, until, sqlval.NullableTrim(actor.MemberID), s.now()); err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			return nil, engine.InvalidCode("validation.devsecops.vex_duplicate", "cve", "c'è già una dichiarazione in vigore per questa CVE con lo stesso pacchetto e la stessa applicazione: revocala prima")
		}
		return nil, err
	}
	applied, ended, err := s.applyStatements(ctx, tx)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"number": number, "cve": cve, "status": status, "until": until.Format(time.DateOnly), "applied": applied}
	if pkg != "" {
		payload["package"] = pkg
	}
	if appID != "" {
		payload["application"] = appID
	}
	if just != "" {
		payload["justification"] = just
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.vex_create", "vuln_statement", id, payload); err != nil {
		return nil, err
	}
	return s.statementResult(ctx, tx, actor, id, applied, ended)
}

// RevokeStatement ritira una dichiarazione in vigore: i finding che seguiva tornano da correggere.
func (s *Service) RevokeStatement(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, note string) (*StatementResult, error) {
	if !canAct(actor) {
		return nil, engine.ErrForbidden
	}
	note = clip(note, 2000)
	if note == "" {
		return nil, engine.Required("note", "spiega perché la ritiri")
	}
	var app *string
	var revoked *time.Time
	if err := tx.QueryRow(ctx, "select application_id::text, revoked_at from vuln_statements where id::text = $1 for update", id).Scan(&app, &revoked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	appID := ""
	if app != nil {
		appID = *app
	}
	if err := s.mayDeclare(ctx, tx, actor, appID); err != nil {
		return nil, err
	}
	if revoked != nil {
		return nil, engine.InvalidCode("validation.devsecops.vex_revoked", "id", "la dichiarazione è già stata ritirata")
	}
	if _, err := tx.Exec(ctx, "update vuln_statements set revoked_at = $2, revoked_by = $3, revoke_note = $4 where id::text = $1",
		id, s.now(), sqlval.NullableTrim(actor.MemberID), note); err != nil {
		return nil, err
	}
	applied, ended, err := s.applyStatements(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.vex_revoke", "vuln_statement", id, map[string]any{"note": note, "reopened": ended}); err != nil {
		return nil, err
	}
	return s.statementResult(ctx, tx, actor, id, applied, ended)
}

func (s *Service) statementResult(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, applied, ended int) (*StatementResult, error) {
	list, err := s.statements(ctx, tx, actor, " where st.id::text = $2", s.today(), id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.ErrNotFound
	}
	return &StatementResult{Statement: list[0], Applied: applied, Ended: ended}, nil
}

// mayDeclare: chi fa sicurezza ovunque; il referente del team owner per un'applicazione del
// suo team.
func (s *Service) mayDeclare(ctx context.Context, tx pgx.Tx, actor engine.Actor, appID string) error {
	if canSecure(actor) {
		return nil
	}
	if appID == "" {
		return engine.InvalidCode("validation.devsecops.vex_security_only", "application", "una dichiarazione per tutte le applicazioni la scrive solo chi fa sicurezza: scegli un'applicazione del tuo team")
	}
	led, err := ledApps(ctx, tx, actor)
	if err != nil {
		return err
	}
	if !slices.Contains(led, appID) {
		return engine.InvalidCode("validation.devsecops.vex_not_lead", "application", "dichiara solo per le applicazioni del team che guidi; per le altre chiedi a chi fa sicurezza")
	}
	return nil
}

// applyStatements allinea i finding alle dichiarazioni in vigore: chi corrisponde a un «non ci
// riguarda» esce dal lavoro da fare, chi non corrisponde più torna da correggere (o chiuso, se
// nel frattempo è sparito dai report), e ogni finding da correggere ricorda la dichiarazione
// che lo riguarda. Restituisce quanti sono usciti e quanti sono tornati.
func (s *Service) applyStatements(ctx context.Context, tx pgx.Tx) (applied, ended int, err error) {
	now, today := s.now(), s.today()
	// Tornano: la dichiarazione è scaduta, revocata o superata da una più specifica.
	tag, err := tx.Exec(ctx, `
		with old as (
		  select f.id from findings f
		  left join lateral vuln_best_statement(f.cve, f.aliases, f.package, f.application_element_id, $2::date) b on true
		  where f.stage = 'not_affected' and (b.id is null or b.status <> 'not_affected')
		  for update of f),
		upd as (update findings f set
		    stage = case when f.status = 'fixed' then 'closed' else 'open' end,
		    closed_at = case when f.status = 'fixed' then $1::timestamptz else null end,
		    closed_reason = case when f.status = 'fixed' then 'auto' else null end,
		    statement_id = null, notice_level = 0
		  from old where f.id = old.id returning f.id, f.stage)
		insert into vuln_events (tenant_id, finding_id, at, kind, from_stage, to_stage, note)
		select app_tenant(), id, $1, 'vex_ended', 'not_affected', stage, 'La dichiarazione «non ci riguarda» non vale più (scaduta, ritirata o sostituita)' from upd`,
		now, today)
	if err != nil {
		return 0, 0, err
	}
	ended = int(tag.RowsAffected())
	// Escono: da correggere, senza una richiesta di eccezione in corso, con un «non ci riguarda».
	tag, err = tx.Exec(ctx, `
		with old as (
		  select f.id, f.stage, b.id as sid, b.number, b.justification, b.created_by from findings f
		  join lateral vuln_best_statement(f.cve, f.aliases, f.package, f.application_element_id, $2::date) b on true
		  where f.stage in `+openStages+` and f.exception_id is null and b.status = 'not_affected'
		  for update of f),
		upd as (update findings f set stage = 'not_affected', statement_id = old.sid, closed_at = $1::timestamptz, closed_reason = 'not_affected'
		  from old where f.id = old.id returning f.id, old.stage as from_stage, old.number, old.justification, old.created_by)
		insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, from_stage, to_stage, note)
		select app_tenant(), u.id, $1, u.created_by, 'vex', u.from_stage, 'not_affected',
		       'VEX-' || u.number || ': non ci riguarda (' || coalesce(j.name, u.justification) || ')'
		from upd u left join unnest($3::text[], $4::text[]) as j(code, name) on j.code = u.justification`,
		now, today, VEXJustifications, justificationNames())
	if err != nil {
		return 0, 0, err
	}
	applied = int(tag.RowsAffected())
	// Da correggere: ricordano la dichiarazione «ci riguarda» (o nessuna).
	if _, err := tx.Exec(ctx, `
		update findings f set statement_id = b.sid
		from (select f2.id, (select x.id from vuln_best_statement(f2.cve, f2.aliases, f2.package, f2.application_element_id, $1::date) x) as sid
		      from findings f2 where f2.stage in `+openStages+`) b
		where f.id = b.id and f.statement_id is distinct from b.sid`, today); err != nil {
		return 0, 0, err
	}
	if ended > 0 {
		pol, err := loadVulnPolicy(ctx, tx)
		if err != nil {
			return 0, 0, err
		}
		if _, err := s.recomputeDue(ctx, tx, pol, ""); err != nil {
			return 0, 0, err
		}
	}
	return applied, ended, nil
}

func justificationNames() []string {
	out := make([]string, len(VEXJustifications))
	for i, j := range VEXJustifications {
		out[i] = VEXJustificationNames[j]
	}
	return out
}
