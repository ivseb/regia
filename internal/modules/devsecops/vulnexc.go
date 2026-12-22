package devsecops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/modules/deadlines"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Eccezioni sulle vulnerabilità (accettazione del rischio). Chi corregge motiva, indica fino
// a quando e, se vuole, il rischio del registro dei rischi a cui si collega; l'approvazione
// passa dal motore delle approvazioni con la politica «@vuln_exception», a soglie sulla
// gravità più alta tra le vulnerabilità coperte (1 bassa … 4 critica). Chi chiede non decide.
// Approvata, l'eccezione ferma l'orologio; alla scadenza (o alla revoca) le vulnerabilità
// tornano da correggere e l'escalation riparte.

const (
	SubjectVulnException = "vuln_exception"
	PolicyVulnException  = "@vuln_exception"
)

// UseApprovals collega le eccezioni al motore delle approvazioni: la reazione all'esito e la
// separazione dei compiti. Senza, le eccezioni non si possono chiedere.
func (s *Service) UseApprovals(ap *approval.Service) {
	if ap == nil {
		return
	}
	s.Ap = ap
	ap.OnClose(SubjectVulnException, s.closeException)
	ap.SeparateRequester(SubjectVulnException)
}

// ExceptionInput è la richiesta di eccezione su una o più vulnerabilità.
type ExceptionInput struct {
	IDs          []string `json:"ids"`
	Reason       string   `json:"reason"`
	Until        string   `json:"until"` // AAAA-MM-GG
	Compensating string   `json:"compensating"`
	Risk         string   `json:"risk"` // chiave di un rischio del registro, facoltativa
	// Kind: «eccezione» (accetta il rischio, default) o «piano_rimedio» (si impegna a tappe, con Until come data obiettivo).
	Kind  string      `json:"kind"`
	Steps []StepInput `json:"steps"`
}

// Tipi di eccezione.
const (
	KindException = "exception"
	KindPlan      = "remediation_plan"
)

// StepInput è una tappa di un piano di rimedio.
type StepInput struct {
	Action string `json:"action"`
	Due    string `json:"due"` // AAAA-MM-GG, non oltre la data obiettivo
	Owner  string `json:"owner"`
}

// StepView è una tappa con il suo stato.
type StepView struct {
	ID       string     `json:"id"`
	Ordinal  int        `json:"ordinal"`
	Action   string     `json:"action"`
	Due      string     `json:"due"`
	DaysLeft int        `json:"days_left"`
	Late     bool       `json:"late"`
	OwnerID  *string    `json:"owner_id"`
	Owner    *string    `json:"owner"`
	Done     bool       `json:"done"`
	DoneBy   *string    `json:"done_by"`
	DoneAt   *time.Time `json:"done_at"`
	Note     string     `json:"note"`
}

// ExceptionView è un'eccezione con le sue vulnerabilità.
type ExceptionView struct {
	ID             string     `json:"id"`
	Key            string     `json:"key"`
	ApplicationID  string     `json:"application_id"`
	ApplicationKey string     `json:"application_key"`
	Application    string     `json:"application"`
	Reason         string     `json:"reason"`
	Compensating   string     `json:"compensating"`
	Until          string     `json:"until"`
	DaysLeft       int        `json:"days_left"`
	Status         string     `json:"status"`
	RiskScore      int        `json:"risk_score"`
	RiskKey        *string    `json:"risk_key"`
	RiskTitle      *string    `json:"risk_title"`
	Findings       int        `json:"findings"`
	Worst          string     `json:"worst"`
	RequestedBy    *string    `json:"requested_by"`
	RequestedAt    time.Time  `json:"requested_at"`
	DecidedAt      *time.Time `json:"decided_at"`
	Waiting        []string   `json:"waiting"`
	CVEs           []string   `json:"cves,omitempty"`
	// Piano di rimedio, classe di deroga e catena dei rinnovi.
	Kind         string     `json:"kind"`
	Steps        []StepView `json:"steps"`
	ClassKey     *string    `json:"class_key"`
	ClassName    *string    `json:"class_name"`
	RenewalCount int        `json:"renewal_count"`
	MaxRenewals  *int       `json:"max_renewals"`
	RenewalOf    *string    `json:"renewal_of"`
	RenewedBy    *string    `json:"renewed_by"`
}

const selectVulnExc = `
	select x.id::text, 'EV-' || x.number, x.application_id::text, e.ref, e.title, x.reason, x.compensating, x.until,
	       x.status, x.risk_score, re.ref, re.title,
	       (select count(*) from vuln_exception_findings l where l.exception_id = x.id),
	       coalesce((select (array_agg(f.severity order by case f.severity when 'critical' then 4 when 'high' then 3 when 'medium' then 2 else 1 end desc))[1]
	                 from vuln_exception_findings l join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id where l.exception_id = x.id), ''),
	       m.display_name, x.requested_at, x.decided_at, x.approval_request_id::text,
	       x.kind, x.renewal_count, wc.key, wc.name, wc.max_renewals,
	       (select 'EV-' || o.number from vuln_exceptions o where o.tenant_id = x.tenant_id and o.id = x.renewal_of),
	       (select 'EV-' || n.number from vuln_exceptions n where n.tenant_id = x.tenant_id and n.renewal_of = x.id order by n.number desc limit 1)
` + exceptionFrom

const exceptionFrom = ` from vuln_exceptions x
	left join waiver_classes wc on wc.tenant_id = x.tenant_id and wc.id = x.waiver_class_id
	join elements e on e.tenant_id = x.tenant_id and e.id = x.application_id
	join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
	left join elements re on re.tenant_id = x.tenant_id and re.id = x.risk_element_id
	left join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
	left join members m on m.tenant_id = x.tenant_id and m.id = x.requested_by`

// scanExceptions resta con SQL testuale: il filtro, l'ordine, la finestra di pagina e il perimetro dei team (deadlines.TeamExceptionSQL)
// si compongono a runtime e lo stesso frammento serve anche al conteggio della pagina.
func (s *Service) scanExceptions(ctx context.Context, tx pgx.Tx, where, order string, args ...any) ([]ExceptionView, error) {
	rows, err := tx.Query(ctx, selectVulnExc+" "+where+" "+order, args...)
	if err != nil {
		return nil, err
	}
	today := s.Today()
	type row struct {
		v   ExceptionView
		req *string
	}
	var list []row
	for rows.Next() {
		var r row
		var until time.Time
		if err := rows.Scan(&r.v.ID, &r.v.Key, &r.v.ApplicationID, &r.v.ApplicationKey, &r.v.Application, &r.v.Reason, &r.v.Compensating, &until,
			&r.v.Status, &r.v.RiskScore, &r.v.RiskKey, &r.v.RiskTitle, &r.v.Findings, &r.v.Worst, &r.v.RequestedBy, &r.v.RequestedAt, &r.v.DecidedAt, &r.req,
			&r.v.Kind, &r.v.RenewalCount, &r.v.ClassKey, &r.v.ClassName, &r.v.MaxRenewals, &r.v.RenewalOf, &r.v.RenewedBy); err != nil {
			rows.Close()
			return nil, err
		}
		r.v.Until = until.Format(time.DateOnly)
		r.v.DaysLeft = int(until.Sub(today).Hours() / 24)
		r.v.Waiting = []string{}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]ExceptionView, 0, len(list))
	for _, r := range list {
		if r.v.Status == "pending" && r.req != nil {
			w, err := waitingFor(ctx, tx, *r.req)
			if err != nil {
				return nil, err
			}
			r.v.Waiting = w
		}
		r.v.Steps = []StepView{}
		if r.v.Kind == KindPlan {
			if r.v.Steps, err = s.stepsOf(ctx, tx, r.v.ID); err != nil {
				return nil, err
			}
		}
		out = append(out, r.v)
	}
	return out, nil
}

// waitingFor: chi deve ancora decidere il passo attivo di una richiesta.
func waitingFor(ctx context.Context, tx pgx.Tx, requestID string) ([]string, error) {
	return vulnsql.New(tx).ExceptionWaiting(ctx, requestID)
}

func (s *Service) Today() time.Time {
	n := s.NowUTC()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// ListExceptions elenca le eccezioni (le più recenti prima); status vuoto = tutte.
func (s *Service) ListExceptions(ctx context.Context, tx pgx.Tx, actor engine.Actor, status string, page *HistoryPage) ([]ExceptionView, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	where, args := "", []any{}
	if status != "" {
		where, args = "where x.status = $1", []any{status}
	}
	if err := page.Count(ctx, tx, exceptionFrom+" "+where, args...); err != nil {
		return nil, err
	}
	out, err := s.scanExceptions(ctx, tx, where, "order by x.number desc,x.id"+page.Window(" limit 300"), args...)
	if out == nil {
		out = []ExceptionView{}
	}
	return out, err
}

// ListTeamExceptions elenca eccezioni e piani di rimedio dei team di cui il membro è referente: è ciò che apre
// chi non legge le vulnerabilità ma risponde di un team (stesso perimetro della coda delle scadenze). Chi non è
// referente di nessun team non ha un elenco da aprire.
func (s *Service) ListTeamExceptions(ctx context.Context, tx pgx.Tx, memberID, status string, page *HistoryPage) ([]ExceptionView, error) {
	out := []ExceptionView{}
	var leads bool
	if memberID != "" {
		var err error
		if leads, err = vulnsql.New(tx).ManagesTeam(ctx, memberID); err != nil {
			return nil, err
		}
	}
	if !leads {
		return nil, engine.ErrForbidden
	}
	where, args := "where "+deadlines.TeamExceptionSQL("x", "$1::uuid"), []any{memberID}
	if status != "" {
		where, args = where+" and x.status = $2", append(args, status)
	}
	// Solo le applicazioni che può vedere: la riservatezza vale comunque.
	where += " and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))"
	if err := page.Count(ctx, tx, exceptionFrom+" "+where, args...); err != nil {
		return nil, err
	}
	list, err := s.scanExceptions(ctx, tx, where, "order by x.number desc,x.id"+page.Window(" limit 300"), args...)
	if list != nil {
		out = list
	}
	return out, err
}

func asReader(memberID string) engine.Actor {
	if memberID == "" {
		memberID = "00000000-0000-0000-0000-000000000000"
	}
	return engine.Actor{MemberID: memberID, Permissions: []string{rbac.ElementRead}}
}

// RequestException apre una eccezione per ogni applicazione delle vulnerabilità indicate.
func (s *Service) RequestException(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ExceptionInput) ([]ExceptionView, error) {
	if !CanAct(actor) {
		return nil, engine.ErrForbidden
	}
	if s.Ap == nil {
		return nil, engine.InvalidCode("validation.devsecops.approval_unavailable", "approval", "motore delle approvazioni non disponibile")
	}
	ids := dedupe(in.IDs)
	if len(ids) == 0 {
		return nil, engine.Required("ids", "scegli almeno una vulnerabilità")
	}
	if len(ids) > maxBulk {
		return nil, engine.InvalidParams("validation.devsecops.vuln_bulk_limit", "ids", map[string]any{"max": maxBulk}, "al massimo %d vulnerabilità per volta", maxBulk)
	}
	reason := Clip(in.Reason, 4000)
	if reason == "" {
		return nil, engine.Required("reason", "spiega perché la vulnerabilità si accetta")
	}
	pol, err := LoadVulnPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	until, err := time.Parse(time.DateOnly, strings.TrimSpace(in.Until))
	if err != nil {
		return nil, engine.Required("until", "indica fino a quando vale l'eccezione (AAAA-MM-GG)")
	}
	today := s.Today()
	if !until.After(today) {
		return nil, engine.InvalidCode("validation.devsecops.exception_until_past", "until", "la scadenza dell'eccezione deve essere futura")
	}
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		kind = KindException
	}
	if kind != KindException && kind != KindPlan {
		return nil, engine.InvalidValue("kind", "tipo non ammesso: eccezione o piano di rimedio")
	}
	steps, err := s.checkSteps(ctx, tx, kind, in.Steps, until, today)
	if err != nil {
		return nil, err
	}
	riskID := ""
	if r := strings.TrimSpace(in.Risk); r != "" {
		id, _, _, typ, err := ElementRef(ctx, tx, r)
		if err != nil || typ != "risk" {
			return nil, engine.NotFound("risk", "", "rischio inesistente: %s", r)
		}
		riskID = id
	}
	if err := Lock(ctx, tx, "dso/vulnexc"); err != nil {
		return nil, err
	}
	fs, err := lockExceptionFindings(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	if len(fs) != len(ids) {
		return nil, engine.ErrNotFound
	}
	byApp := map[string][]vulnExcFinding{}
	var apps []string
	noApp, wrong := 0, 0
	for _, x := range fs {
		switch {
		case x.app == "":
			noApp++
		case x.taken || !slices.Contains([]string{"open", "taken", "in_progress"}, x.stage):
			wrong++
		default:
			if byApp[x.app] == nil {
				apps = append(apps, x.app)
			}
			byApp[x.app] = append(byApp[x.app], x)
		}
	}
	if len(apps) == 0 {
		switch {
		case noApp > 0:
			return nil, engine.InvalidCode("validation.devsecops.exception_service_no_app", "ids", "le vulnerabilità di un servizio senza applicazione non si possono mettere in eccezione: associa prima il servizio a un'applicazione")
		default:
			return nil, engine.InvalidCode("validation.devsecops.exception_none_eligible", "ids", "nessuna delle vulnerabilità scelte è da correggere o senza una richiesta in corso")
		}
	}
	var created []string
	for _, appID := range apps {
		list := byApp[appID]
		score, worst := 1, "low"
		for _, x := range list {
			if sevScore(x.sev) >= score {
				worst = x.sev
			}
			score = max(score, sevScore(x.sev))
		}
		class, err := s.classFor(ctx, tx, appID, kind, worst, 0)
		if err != nil {
			return nil, err
		}
		if kind == KindPlan && score < 3 {
			return nil, engine.InvalidCode("validation.waivers.plan_severity", "kind", "un piano di rimedio si chiede per vulnerabilità alte o critiche")
		}
		if kind == KindPlan && score == 4 && class == nil {
			return nil, engine.InvalidCode("validation.waivers.plan_critical", "kind", "per le vulnerabilità critiche il piano di rimedio serve una classe di deroga che lo ammetta")
		}
		maxDays := pol.MaxExceptionDays
		if class != nil {
			maxDays = class.MaxDays
		}
		if until.After(today.AddDate(0, 0, maxDays)) {
			return nil, engine.InvalidParams("validation.devsecops.exception_too_long", "until", map[string]any{"max": daysText(maxDays)}, "un'eccezione dura al massimo %s", daysText(maxDays))
		}
		q := vulnsql.New(tx)
		number, err := q.NextExceptionNumber(ctx)
		if err != nil {
			return nil, err
		}
		excID := db.NewID()
		var classID *string
		if class != nil {
			classID = &class.ID
		}
		if err := q.InsertException(ctx, vulnsql.InsertExceptionParams{ID: excID, Number: number, ApplicationID: appID, Reason: reason,
			Compensating: Clip(in.Compensating, 4000), Until: until, RiskScore: int32(score), RiskElementID: sqlval.OptionalString(riskID),
			RequestedBy: sqlval.OptionalString(actor.MemberID), RequestedAt: s.NowUTC(), Kind: kind, WaiverClassID: classID}); err != nil {
			return nil, err
		}
		if err := insertSteps(ctx, tx, excID, steps); err != nil {
			return nil, err
		}
		fids := make([]string, len(list))
		for i, x := range list {
			fids[i] = x.id
		}
		if err := q.InsertExceptionFindings(ctx, vulnsql.InsertExceptionFindingsParams{ExceptionID: excID, FindingIds: fids}); err != nil {
			return nil, err
		}
		if err := q.TakeFindingsForException(ctx, vulnsql.TakeFindingsForExceptionParams{ExceptionID: excID, FindingIds: fids}); err != nil {
			return nil, err
		}
		el, err := s.Eng.Get(ctx, tx, asReader(actor.MemberID), appID)
		if err != nil {
			return nil, err
		}
		label := "Eccezione per vulnerabilità"
		if kind == KindPlan {
			label = "Piano di rimedio"
		}
		cs := s.caseOf(ctx, tx, appID, kind, worst, 0)
		reqID, err := s.Ap.OpenSubjectWith(ctx, tx, actor, el, SubjectVulnException, PolicyVulnException, label, approval.Facts{Risk: &score, Extra: cs.Extra(class)})
		if err != nil {
			return nil, err
		}
		if reqID == "" {
			return nil, engine.InvalidCode("validation.devsecops.exception_no_policy", "approval", "nessuna politica di approvazione delle eccezioni: configurala in Configurazione → Regole delle vulnerabilità")
		}
		if err := q.SetExceptionApproval(ctx, vulnsql.SetExceptionApprovalParams{ID: excID, ApprovalRequestID: reqID}); err != nil {
			return nil, err
		}
		requestedAt := s.NowUTC()
		if err := q.InsertExceptionRequestedEvents(ctx, vulnsql.InsertExceptionRequestedEventsParams{FindingIds: fids, At: requestedAt,
			ActorID: sqlval.OptionalString(actor.MemberID), Note: "EV-" + fmt.Sprint(number) + ": " + Clip(reason, 300)}); err != nil {
			return nil, err
		}
		if riskID != "" {
			if err := linkRisk(ctx, tx, actor, riskID, appID); err != nil {
				return nil, err
			}
		}
		if err := vulnAudit(ctx, tx, actor, "devsecops.vuln_exception_requested", "vuln_exception", excID, vulnExceptionRequestedAudit{
			Number: number, Application: appID, Findings: len(list), Until: until.Format(time.DateOnly), Score: score}); err != nil {
			return nil, err
		}
		created = append(created, excID)
	}
	return s.exceptionsByID(ctx, tx, created)
}

func (s *Service) exceptionsByID(ctx context.Context, tx pgx.Tx, ids []string) ([]ExceptionView, error) {
	if len(ids) == 0 {
		return []ExceptionView{}, nil
	}
	return s.scanExceptions(ctx, tx, "where x.id = any($1::uuid[])", "order by x.number", ids)
}

// linkRisk collega il rischio all'applicazione con la relazione «risk_of» del registro dei
// rischi, se il tipo di relazione esiste e il collegamento manca.
func linkRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, riskID, appID string) error {
	return vulnsql.New(tx).LinkRiskToApplication(ctx, vulnsql.LinkRiskToApplicationParams{RiskID: riskID, ApplicationID: appID,
		CreatedBy: sqlval.OptionalString(actor.MemberID)})
}

// SetExceptionRisk collega (o scollega, con ref vuoto) l'eccezione a un rischio del registro.
func (s *Service) SetExceptionRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, ref string) (*ExceptionView, error) {
	if !CanAct(actor) {
		return nil, engine.ErrForbidden
	}
	q := vulnsql.New(tx)
	exc, err := q.ExceptionForRisk(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	appID := exc.ApplicationID
	riskID := ""
	if ref = strings.TrimSpace(ref); ref != "" {
		rid, _, _, typ, err := ElementRef(ctx, tx, ref)
		if err != nil || typ != "risk" {
			return nil, engine.NotFound("risk", "", "rischio inesistente: %s", ref)
		}
		riskID = rid
		if err := linkRisk(ctx, tx, actor, riskID, appID); err != nil {
			return nil, err
		}
	}
	if err := q.SetExceptionRiskElement(ctx, vulnsql.SetExceptionRiskElementParams{ID: id, RiskElementID: sqlval.OptionalString(riskID)}); err != nil {
		return nil, err
	}
	if err := vulnAudit(ctx, tx, actor, "devsecops.vuln_exception_risk", "vuln_exception", id, struct {
		Risk string `json:"risk"`
	}{riskID}); err != nil {
		return nil, err
	}
	v, err := s.exceptionsByID(ctx, tx, []string{id})
	if err != nil || len(v) == 0 {
		return nil, err
	}
	return &v[0], nil
}

// RevokeException ritira un'eccezione in attesa o in vigore: le vulnerabilità tornano da correggere.
func (s *Service) RevokeException(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, comment string) (*ExceptionView, error) {
	exc, err := vulnsql.New(tx).ExceptionRequester(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	if !CanConfigure(actor) && !(exc.RequestedBy != nil && *exc.RequestedBy == actor.MemberID && CanAct(actor)) {
		return nil, engine.ErrForbidden
	}
	if exc.Status != "pending" && exc.Status != "approved" {
		return nil, engine.InvalidCode("validation.devsecops.exception_closed", "status", "l'eccezione è già conclusa")
	}
	if err := s.endException(ctx, tx, actor, id, "revoked", Clip(comment, 1000)); err != nil {
		return nil, err
	}
	v, err := s.exceptionsByID(ctx, tx, []string{id})
	if err != nil || len(v) == 0 {
		return nil, err
	}
	return &v[0], nil
}

// endException chiude un'eccezione (scaduta o revocata): annulla l'approvazione ancora in
// corso, rimette le vulnerabilità da correggere e ne riallinea la presenza nei report.
func (s *Service) endException(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, status, note string) error {
	q := vulnsql.New(tx)
	closedAt := s.NowUTC()
	reqID, err := q.EndException(ctx, vulnsql.EndExceptionParams{ID: id, Status: status, ClosedAt: &closedAt})
	if err != nil {
		return err
	}
	if reqID != nil {
		cancelled, err := q.CancelExceptionApproval(ctx, vulnsql.CancelExceptionApprovalParams{ID: *reqID, ClosedAt: &closedAt})
		if err != nil {
			return err
		}
		if cancelled > 0 {
			if err := q.SkipPendingApprovalSteps(ctx, *reqID); err != nil {
				return err
			}
			if err := q.RefreshApprovalAssignees(ctx, *reqID); err != nil {
				return err
			}
		}
	}
	kind := "exception_" + status
	svcs, err := q.ReleaseExceptionFindings(ctx, vulnsql.ReleaseExceptionFindingsParams{ExceptionID: id, At: s.NowUTC(),
		ActorID: sqlval.OptionalString(actor.MemberID), Kind: kind, Note: note})
	if err != nil {
		return err
	}
	for _, sv := range svcs {
		if err := s.RefreshFindings(ctx, tx, sv); err != nil {
			return err
		}
	}
	return vulnAudit(ctx, tx, actor, "devsecops.vuln_"+kind, "vuln_exception", id, struct {
		Findings string `json:"findings"`
	}{"all"})
}

// closeException applica l'esito dell'approvazione.
func (s *Service) closeException(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, outcome, comment string) error {
	q := vulnsql.New(tx)
	exc, err := q.ExceptionByApproval(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	id, appID, number, until, renewalOf := exc.ID, exc.ApplicationID, exc.Number, exc.Until, exc.RenewalOf
	key := fmt.Sprintf("EV-%d", number)
	members := []string{}
	if exc.RequestedBy != nil {
		members = append(members, *exc.RequestedBy)
	}
	now := s.NowUTC()
	switch outcome {
	case "approved", "approved_with_conditions":
		if err := q.ApproveException(ctx, vulnsql.ApproveExceptionParams{ID: id, DecidedAt: &now}); err != nil {
			return err
		}
		if renewalOf != nil {
			// Il rinnovo prende le vulnerabilità della precedente (anche quelle che la scadenza aveva liberato), che passa a «rinnovata».
			if err := q.MoveFindingsToRenewal(ctx, vulnsql.MoveFindingsToRenewalParams{ID: id, RenewalOf: *renewalOf}); err != nil {
				return err
			}
			if err := q.MarkExceptionRenewed(ctx, vulnsql.MarkExceptionRenewedParams{ID: *renewalOf, ClosedAt: &now}); err != nil {
				return err
			}
		}
		if err := q.AcceptExceptionFindings(ctx, vulnsql.AcceptExceptionFindingsParams{ExceptionID: id, At: now,
			ActorID: sqlval.OptionalString(actor.MemberID), Note: key + " fino al " + until.Format(time.DateOnly)}); err != nil {
			return err
		}
		if err := vulnAudit(ctx, tx, actor, "devsecops.vuln_exception_approved", "vuln_exception", id, vulnExceptionDecisionAudit{Number: number}); err != nil {
			return err
		}
		return s.NotifyVuln(ctx, tx, appID, actor.MemberID, members, nil, vulnExceptionNotice{Event: "vuln_exception_approved", Exception: key, Until: until.Format("02/01/2006")})
	default:
		if err := q.RejectException(ctx, vulnsql.RejectExceptionParams{ID: id, DecidedAt: &now}); err != nil {
			return err
		}
		if err := q.RejectExceptionFindings(ctx, vulnsql.RejectExceptionFindingsParams{ExceptionID: id, At: now,
			ActorID: sqlval.OptionalString(actor.MemberID), Note: Clip(key+": "+comment, 500)}); err != nil {
			return err
		}
		if err := vulnAudit(ctx, tx, actor, "devsecops.vuln_exception_rejected", "vuln_exception", id, vulnExceptionDecisionAudit{Number: number, Outcome: &outcome}); err != nil {
			return err
		}
		return s.NotifyVuln(ctx, tx, appID, actor.MemberID, members, nil, vulnExceptionNotice{Event: "vuln_exception_rejected", Exception: key})
	}
}

// NotifyVuln manda una notifica sull'applicazione ai membri e ai gruppi indicati.
func (s *Service) NotifyVuln(ctx context.Context, tx pgx.Tx, appID, actorID string, members, groups []string, payload any) error {
	if len(members) == 0 && len(groups) == 0 {
		return nil
	}
	_, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindVulnerability, ElementID: appID, ActorID: actorID, Members: members, Groups: groups}, payload)
	return err
}

// ExpireExceptions chiude le eccezioni scadute e avvisa di quelle che stanno per scadere.
// Restituisce quante ne ha chiuse e quanti avvisi ha mandato.
func (s *Service) ExpireExceptions(ctx context.Context, tx pgx.Tx, pol VulnPolicy) (expired, notices int, err error) {
	today := s.Today()
	q := vulnsql.New(tx)
	ids, err := q.LapsedExceptionIDs(ctx, today)
	if err != nil {
		return 0, 0, err
	}
	for _, id := range ids {
		exc, err := q.LapsedExceptionDetail(ctx, id)
		if err != nil {
			return expired, notices, err
		}
		appID, until := exc.ApplicationID, exc.Until
		key := fmt.Sprintf("EV-%d", exc.Number)
		if err := s.endException(ctx, tx, engine.Actor{}, id, "expired", "L'eccezione è scaduta il "+until.Format("02/01/2006")); err != nil {
			return expired, notices, err
		}
		members := []string{}
		if exc.RequestedBy != nil {
			members = append(members, *exc.RequestedBy)
		}
		lead, err := teamLeads(ctx, tx, appID)
		if err != nil {
			return expired, notices, err
		}
		if err := s.NotifyVuln(ctx, tx, appID, "", append(members, lead...), nil, vulnExceptionNotice{Event: "vuln_exception_expired", Exception: key}); err != nil {
			return expired, notices, err
		}
		expired++
	}
	if pol.ExceptionNoticeDays > 0 {
		dues, err := q.ExpiringExceptions(ctx, vulnsql.ExpiringExceptionsParams{Today: today, Days: int32(pol.ExceptionNoticeDays)})
		if err != nil {
			return expired, notices, err
		}
		for _, d := range dues {
			sentAt := s.NowUTC()
			if err := q.MarkExceptionNoticeSent(ctx, vulnsql.MarkExceptionNoticeSentParams{ID: d.ID, NoticeSentAt: &sentAt}); err != nil {
				return expired, notices, err
			}
			members := []string{}
			if d.RequestedBy != nil {
				members = append(members, *d.RequestedBy)
			}
			lead, err := teamLeads(ctx, tx, d.ApplicationID)
			if err != nil {
				return expired, notices, err
			}
			if err := s.NotifyVuln(ctx, tx, d.ApplicationID, "", append(members, lead...), nil, vulnExceptionNotice{Event: "vuln_exception_expiring",
				Exception: fmt.Sprintf("EV-%d", d.Number), Until: d.Until.Format("02/01/2006")}); err != nil {
				return expired, notices, err
			}
			notices++
		}
	}
	return expired, notices, nil
}

func teamLeads(ctx context.Context, tx pgx.Tx, appID string) ([]string, error) {
	return vulnsql.New(tx).ApplicationTeamManagers(ctx, appID)
}

// ---------------------------------------------------------------------------
// Politica di approvazione delle eccezioni

// ExceptionPolicy è la politica: regole in ordine, vince la prima con la soglia vera.
type ExceptionPolicy struct {
	ID    string          `json:"id"`
	Rules []approval.Rule `json:"rules"`
}

// GetExceptionPolicy legge la politica (regole vuote se non è configurata).
func (s *Service) GetExceptionPolicy(ctx context.Context, tx pgx.Tx) (*ExceptionPolicy, error) {
	p := &ExceptionPolicy{Rules: []approval.Rule{}}
	row, err := vulnsql.New(tx).ExceptionPolicy(ctx, PolicyVulnException)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	p.ID = row.ID
	var pol approval.Policy
	if err := json.Unmarshal(row.Rules, &pol); err != nil {
		return nil, err
	}
	if pol.Rules != nil {
		p.Rules = pol.Rules
	}
	return p, nil
}

// UpdateExceptionPolicy salva la politica. Ogni regola ha almeno un passo con approvatori
// esistenti: un'eccezione non si approva da sola.
func (s *Service) UpdateExceptionPolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, rules []approval.Rule) (*ExceptionPolicy, error) {
	if !CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	if len(rules) == 0 || len(rules) > 10 {
		return nil, engine.Required("rules", "servono da 1 a 10 regole")
	}
	for i, r := range rules {
		if r.When.AmountGT != nil || r.When.AmountLTE != nil || r.When.Driver != "" {
			return nil, engine.InvalidParams("validation.devsecops.rule_score_only", "rules", map[string]any{"rule": i + 1}, "regola %d: valgono solo le soglie sul punteggio (1 bassa … 4 critica)", i+1)
		}
		if len(r.Steps) == 0 {
			return nil, engine.InvalidParams("validation.devsecops.rule_needs_step", "rules", map[string]any{"rule": i + 1}, "regola %d: serve almeno un passo di approvazione", i+1)
		}
		for j, st := range r.Steps {
			if len(st.Approvers) == 0 {
				return nil, engine.InvalidParams("validation.devsecops.rule_step_no_approvers", "rules", map[string]any{"rule": i + 1, "step": j + 1}, "regola %d, passo %d: senza approvatori", i+1, j+1)
			}
			for _, a := range st.Approvers {
				n := 0
				for _, v := range []string{a.Role, a.Body, a.Member} {
					if v != "" {
						n++
					}
				}
				if n != 1 {
					return nil, engine.InvalidParams("validation.devsecops.rule_approver_kind", "rules", map[string]any{"rule": i + 1, "step": j + 1}, "regola %d, passo %d: ogni approvatore è un ruolo, un organo o una persona", i+1, j+1)
				}
				ok, err := approverExists(ctx, tx, a)
				if err != nil {
					return nil, err
				}
				if !ok {
					return nil, engine.NotFound("rules", "", "regola %d, passo %d: approvatore inesistente", i+1, j+1)
				}
			}
		}
	}
	raw, _ := json.Marshal(struct {
		Rules []approval.Rule `json:"rules"`
	}{rules})
	// Storico di «Chi approva»: la versione in vigore resta per le richieste già aperte.
	if err := approval.RecordStageVersion(ctx, tx, actor.MemberID, PolicyVulnException); err != nil {
		return nil, err
	}
	q := vulnsql.New(tx)
	updated, err := q.UpdateExceptionPolicyRules(ctx, vulnsql.UpdateExceptionPolicyRulesParams{Stage: PolicyVulnException, Rules: raw})
	if err != nil {
		return nil, err
	}
	if updated == 0 {
		if err := q.InsertExceptionPolicy(ctx, vulnsql.InsertExceptionPolicyParams{ID: db.NewID(), Stage: PolicyVulnException, Rules: raw}); err != nil {
			return nil, err
		}
	}
	if err := vulnAudit(ctx, tx, actor, "devsecops.vuln_exception_policy", "approval_policy", "", struct {
		Rules int `json:"rules"`
	}{len(rules)}); err != nil {
		return nil, err
	}
	return s.GetExceptionPolicy(ctx, tx)
}
