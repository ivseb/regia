package vulns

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
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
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

// CveRe è la forma ammessa per l'identificativo di una vulnerabilità (CVE, GHSA o simili):
// maiuscole, cifre e . _ : -, da 3 a 100 caratteri.
var CveRe = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._:-]{2,99}$`)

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
	// Waiting: quanti restano da correggere finché una seconda persona non conferma.
	Waiting int `json:"waiting"`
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
func (s *Service) ListStatements(ctx context.Context, tx pgx.Tx, actor engine.Actor, cve, state string, page *core.HistoryPage, related bool) ([]Statement, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	args := []any{s.Today()}
	// Le dichiarazioni su un'applicazione riservata nascosta a chi legge non esistono.
	where := " where (ae.id is null or ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))"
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
		where += ` and strpos(lower(concat_ws(' ',st.cve,st.package,ae.title,ae.ref,'VEX-'||st.number)),lower($` + core.Itoa(len(args)) + `::text))>0`
	}
	if err := page.Count(ctx, tx, statementFrom+where+" and $1::date is not null", args...); err != nil {
		return nil, err
	}
	return s.statements(ctx, tx, actor, where+order+page.Window(""), args...)
}

func (s *Service) statements(ctx context.Context, tx pgx.Tx, actor engine.Actor, tail string, args ...any) ([]Statement, error) {
	// SQL testuale: la coda (condizioni, ordine, finestra di pagina) è composta da chi chiama, e lo stesso frammento serve al conteggio della pagina.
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
	led, err := LedApps(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].CanRevoke = out[i].State == "active" && (CanSecure(actor) || (apps[i] != "" && slices.Contains(led, apps[i])))
	}
	return out, nil
}

// LedApps sono le applicazioni il cui team owner è guidato dall'attore: lì il referente
// dichiara da sé. Per chi fa sicurezza non serve (vale ovunque).
func LedApps(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]string, error) {
	if actor.MemberID == "" || CanSecure(actor) {
		return nil, nil
	}
	return vulnsql.New(tx).LedApplications(ctx, actor.MemberID)
}

// CreateStatement scrive una dichiarazione e la applica subito ai finding.
func (s *Service) CreateStatement(ctx context.Context, tx pgx.Tx, actor engine.Actor, in StatementInput) (*StatementResult, error) {
	if !CanAct(actor) {
		return nil, engine.ErrForbidden
	}
	d, err := parseStatement(in, s.Today())
	if err != nil {
		return nil, err
	}
	appID := ""
	if a := strings.TrimSpace(in.Application); a != "" {
		var err error
		if appID, err = vulnsql.New(tx).StatementApplicationByRef(ctx, a); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, engine.InvalidCode("validation.devsecops.vex_application", "application", "applicazione inesistente")
			}
			return nil, err
		}
	}
	if err := s.mayDeclare(ctx, tx, actor, appID); err != nil {
		return nil, err
	}
	if err := core.Lock(ctx, tx, "dso/vex"); err != nil {
		return nil, err
	}
	q := vulnsql.New(tx)
	number, err := q.NextStatementNumber(ctx)
	if err != nil {
		return nil, err
	}
	id := db.NewID()
	if err := q.InsertStatement(ctx, vulnsql.InsertStatementParams{ID: id, Number: number, Cve: d.cve, Package: sqlval.OptionalString(d.pkg),
		ApplicationID: sqlval.OptionalString(appID), Status: d.status, Justification: sqlval.OptionalString(d.just), Note: d.note, Until: d.until,
		CreatedBy: sqlval.OptionalString(actor.MemberID), CreatedAt: s.NowUTC()}); err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			return nil, engine.InvalidCode("validation.devsecops.vex_duplicate", "cve", "c'è già una dichiarazione in vigore per questa CVE con lo stesso pacchetto e la stessa applicazione: revocala prima")
		}
		return nil, err
	}
	applied, ended, err := s.ApplyStatements(ctx, tx)
	if err != nil {
		return nil, err
	}
	payload := vulnStatementCreatedAudit{Number: number, CVE: d.cve, Status: d.status, Until: d.until.Format(time.DateOnly), Applied: applied,
		Package: d.pkg, Application: appID, Justification: d.just}
	if err := vulnAudit(ctx, tx, actor, "devsecops.vex_create", "vuln_statement", id, payload); err != nil {
		return nil, err
	}
	res, err := s.statementResult(ctx, tx, actor, id, applied, ended)
	if err != nil || d.status != "not_affected" {
		return res, err
	}
	if res.Waiting, err = s.statementWaits(ctx, tx, actor, id); err != nil {
		return nil, err
	}
	return res, nil
}

// statementWaits conta i problemi che la dichiarazione toglierà solo dopo la conferma di una seconda persona, e
// avvisa chi può darla.
func (s *Service) statementWaits(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (int, error) {
	apps, err := vulnsql.New(tx).StatementWaiting(ctx, id)
	if err != nil || len(apps) == 0 {
		return 0, err
	}
	n := 0
	for _, a := range apps {
		n += int(a.Findings)
	}
	return n, s.tellSecurity(ctx, tx, actor, apps[0].ApplicationID)
}

// statementDraft sono i campi di una dichiarazione già normalizzati e controllati.
type statementDraft struct {
	cve    string
	pkg    string
	status string
	just   string
	note   string
	until  time.Time
}

func parseStatement(in StatementInput, today time.Time) (statementDraft, error) {
	cve := strings.ToUpper(strings.TrimSpace(in.CVE))
	if cve == "" {
		return statementDraft{}, engine.Required("cve", "indica la CVE")
	}
	if !CveRe.MatchString(cve) {
		return statementDraft{}, engine.InvalidCode("validation.devsecops.vex_cve", "cve", "identificativo non valido (es. CVE-2024-3094 o GHSA-…)")
	}
	pkg := core.Clip(in.Package, 300)
	status := strings.TrimSpace(in.Status)
	just := strings.TrimSpace(in.Justification)
	switch status {
	case "not_affected":
		if just == "" {
			return statementDraft{}, engine.Required("justification", "scegli perché non ci riguarda")
		}
		if !slices.Contains(VEXJustifications, just) {
			return statementDraft{}, engine.InvalidValue("justification", "motivo non valido")
		}
	case "affected":
		just = ""
	default:
		return statementDraft{}, engine.InvalidValue("status", "scegli se ci riguarda o no")
	}
	note := core.Clip(in.Note, 4000)
	if note == "" {
		return statementDraft{}, engine.Required("note", "spiega come lo sai: è ciò che leggerà chi la rivede")
	}
	until, err := time.Parse(time.DateOnly, strings.TrimSpace(in.Until))
	if err != nil {
		return statementDraft{}, engine.Required("until", "indica fino a quando vale (AAAA-MM-GG)")
	}
	if !until.After(today) {
		return statementDraft{}, engine.InvalidCode("validation.devsecops.vex_until_past", "until", "la scadenza deve essere futura")
	}
	if until.After(today.AddDate(0, 0, MaxStatementDays)) {
		return statementDraft{}, engine.InvalidCode("validation.devsecops.vex_too_long", "until", "una dichiarazione dura al massimo un anno, poi si rivede")
	}
	return statementDraft{cve: cve, pkg: pkg, status: status, just: just, note: note, until: until}, nil
}

// RevokeStatement ritira una dichiarazione in vigore: i finding che seguiva tornano da correggere.
func (s *Service) RevokeStatement(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, note string) (*StatementResult, error) {
	if !CanAct(actor) {
		return nil, engine.ErrForbidden
	}
	note = core.Clip(note, 2000)
	if note == "" {
		return nil, engine.Required("note", "spiega perché la ritiri")
	}
	q := vulnsql.New(tx)
	st, err := q.StatementForRevoke(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	appID, revoked := sqlval.Deref(st.ApplicationID), st.RevokedAt
	if err := s.mayDeclare(ctx, tx, actor, appID); err != nil {
		return nil, err
	}
	if revoked != nil {
		return nil, engine.InvalidCode("validation.devsecops.vex_revoked", "id", "la dichiarazione è già stata ritirata")
	}
	revokedAt := s.NowUTC()
	if err := q.RevokeStatement(ctx, vulnsql.RevokeStatementParams{ID: id, RevokedAt: &revokedAt, RevokedBy: sqlval.OptionalString(actor.MemberID), RevokeNote: note}); err != nil {
		return nil, err
	}
	applied, ended, err := s.ApplyStatements(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := vulnAudit(ctx, tx, actor, "devsecops.vex_revoke", "vuln_statement", id, struct {
		Note     string `json:"note"`
		Reopened int    `json:"reopened"`
	}{note, ended}); err != nil {
		return nil, err
	}
	return s.statementResult(ctx, tx, actor, id, applied, ended)
}

func (s *Service) statementResult(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, applied, ended int) (*StatementResult, error) {
	list, err := s.statements(ctx, tx, actor, " where st.id::text = $2", s.Today(), id)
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
	if CanSecure(actor) {
		return nil
	}
	if appID == "" {
		return engine.InvalidCode("validation.devsecops.vex_security_only", "application", "una dichiarazione per tutte le applicazioni la scrive solo chi fa sicurezza: scegli un'applicazione del tuo team")
	}
	led, err := LedApps(ctx, tx, actor)
	if err != nil {
		return err
	}
	if !slices.Contains(led, appID) {
		return engine.InvalidCode("validation.devsecops.vex_not_lead", "application", "dichiara solo per le applicazioni del team che guidi; per le altre chiedi a chi fa sicurezza")
	}
	return nil
}

// ApplyStatements allinea i finding alle dichiarazioni in vigore: chi corrisponde a un «non ci
// riguarda» esce dal lavoro da fare, chi non corrisponde più torna da correggere (o chiuso, se
// nel frattempo è sparito dai report), e ogni finding da correggere ricorda la dichiarazione
// che lo riguarda. Restituisce quanti sono usciti e quanti sono tornati.
func (s *Service) ApplyStatements(ctx context.Context, tx pgx.Tx) (applied, ended int, err error) {
	now, today := s.NowUTC(), s.Today()
	q := vulnsql.New(tx)
	// Tornano: la dichiarazione è scaduta, revocata o superata da una più specifica.
	reopened, err := q.ReopenEndedStatementFindings(ctx, vulnsql.ReopenEndedStatementFindingsParams{Now: now, Today: today})
	if err != nil {
		return 0, 0, err
	}
	ended = int(reopened)
	// Escono: da correggere, senza una richiesta di eccezione in corso, con un «non ci riguarda».
	closed, err := q.CloseFindingsNotAffected(ctx, vulnsql.CloseFindingsNotAffectedParams{Now: now, Today: today, OpenStages: vulnOpenStageList,
		JustificationCodes: VEXJustifications, JustificationNames: justificationNames()})
	if err != nil {
		return 0, 0, err
	}
	applied = int(closed)
	// Da correggere: ricordano la dichiarazione «ci riguarda» (o nessuna).
	if err := q.RememberOpenStatements(ctx, vulnsql.RememberOpenStatementsParams{Today: today, OpenStages: vulnOpenStageList}); err != nil {
		return 0, 0, err
	}
	if ended > 0 {
		pol, err := LoadVulnPolicy(ctx, tx)
		if err != nil {
			return 0, 0, err
		}
		if _, err := s.RecomputeDue(ctx, tx, pol, ""); err != nil {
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
