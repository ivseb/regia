package vulns

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/deadlines"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// exceptionRequest tiene i valori validati di una richiesta di eccezione, condivisi dai
// passi che creano una eccezione per ogni applicazione.
type exceptionRequest struct {
	s      *Service
	actor  engine.Actor
	in     ExceptionInput
	ids    []string
	reason string
	pol    VulnPolicy
	until  time.Time
	today  time.Time
	kind   string
	steps  []stepRow
	riskID string
}

// RequestException apre una eccezione per ogni applicazione delle vulnerabilità indicate.
func (s *Service) RequestException(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ExceptionInput) ([]ExceptionView, error) {
	r, err := s.validateExceptionRequest(ctx, tx, actor, in)
	if err != nil {
		return nil, err
	}
	if err := core.Lock(ctx, tx, "dso/vulnexc"); err != nil {
		return nil, err
	}
	fs, err := lockExceptionFindings(ctx, tx, r.ids)
	if err != nil {
		return nil, err
	}
	if len(fs) != len(r.ids) {
		return nil, engine.ErrNotFound
	}
	if !r.pol.ValidSecretWaivers && slices.ContainsFunc(fs, func(x vulnExcFinding) bool { return x.validSecret }) {
		return nil, engine.InvalidCode("validation.devsecops.exception_valid_secret", "ids", "un segreto ancora valido non si accetta: va revocato, poi tolto dal codice")
	}
	byApp, apps, err := groupExceptionFindings(fs)
	if err != nil {
		return nil, err
	}
	var created []string
	for _, appID := range apps {
		excID, err := r.createForApplication(ctx, tx, appID, byApp[appID])
		if err != nil {
			return nil, err
		}
		created = append(created, excID)
	}
	return s.exceptionsByID(ctx, tx, created)
}

// validateExceptionRequest controlla permessi e dati della richiesta, fino al rischio collegato.
func (s *Service) validateExceptionRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ExceptionInput) (*exceptionRequest, error) {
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
	reason := core.Clip(in.Reason, 4000)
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
	return &exceptionRequest{s: s, actor: actor, in: in, ids: ids, reason: reason, pol: pol, until: until, today: today,
		kind: kind, steps: steps, riskID: riskID}, nil
}

// groupExceptionFindings raggruppa le vulnerabilità per applicazione, nell'ordine in cui
// compaiono, scartando quelle non ammesse; se non ne resta nessuna spiega perché.
func groupExceptionFindings(fs []vulnExcFinding) (map[string][]vulnExcFinding, []string, error) {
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
			return nil, nil, engine.InvalidCode("validation.devsecops.exception_service_no_app", "ids", "le vulnerabilità di un servizio senza applicazione non si possono mettere in eccezione: associa prima il servizio a un'applicazione")
		default:
			return nil, nil, engine.InvalidCode("validation.devsecops.exception_none_eligible", "ids", "nessuna delle vulnerabilità scelte è da correggere o senza una richiesta in corso")
		}
	}
	return byApp, apps, nil
}

// checkClassAndDuration verifica classe di deroga, gravità e durata massima per l'applicazione.
func (r *exceptionRequest) checkClassAndDuration(ctx context.Context, tx pgx.Tx, appID string, score int, worst string) (*deadlines.Class, error) {
	class, err := r.s.classFor(ctx, tx, appID, r.kind, worst, 0)
	if err != nil {
		return nil, err
	}
	if r.kind == KindPlan && score < 3 {
		return nil, engine.InvalidCode("validation.waivers.plan_severity", "kind", "un piano di rimedio si chiede per vulnerabilità alte o critiche")
	}
	if r.kind == KindPlan && score == 4 && class == nil {
		return nil, engine.InvalidCode("validation.waivers.plan_critical", "kind", "per le vulnerabilità critiche il piano di rimedio serve una classe di deroga che lo ammetta")
	}
	maxDays := r.pol.MaxExceptionDays
	if class != nil {
		maxDays = class.MaxDays
	}
	if r.until.After(r.today.AddDate(0, 0, maxDays)) {
		return nil, engine.InvalidParams("validation.devsecops.exception_too_long", "until", map[string]any{"max": daysText(maxDays)}, "un'eccezione dura al massimo %s", daysText(maxDays))
	}
	return class, nil
}

// createForApplication crea l'eccezione di un'applicazione con le sue vulnerabilità e ne
// restituisce l'identificativo.
func (r *exceptionRequest) createForApplication(ctx context.Context, tx pgx.Tx, appID string, list []vulnExcFinding) (string, error) {
	s, actor := r.s, r.actor
	score, worst := 1, "low"
	for _, x := range list {
		if sevScore(x.sev) >= score {
			worst = x.sev
		}
		score = max(score, sevScore(x.sev))
	}
	class, err := r.checkClassAndDuration(ctx, tx, appID, score, worst)
	if err != nil {
		return "", err
	}
	q := vulnsql.New(tx)
	number, err := q.NextExceptionNumber(ctx)
	if err != nil {
		return "", err
	}
	excID := db.NewID()
	var classID *string
	if class != nil {
		classID = &class.ID
	}
	if err := q.InsertException(ctx, vulnsql.InsertExceptionParams{ID: excID, Number: number, ApplicationID: appID, Reason: r.reason,
		Compensating: core.Clip(r.in.Compensating, 4000), Until: r.until, RiskScore: int32(score), RiskElementID: sqlval.OptionalString(r.riskID),
		RequestedBy: sqlval.OptionalString(actor.MemberID), RequestedAt: s.NowUTC(), Kind: r.kind, WaiverClassID: classID}); err != nil {
		return "", err
	}
	if err := insertSteps(ctx, tx, excID, r.steps); err != nil {
		return "", err
	}
	fids := make([]string, len(list))
	for i, x := range list {
		fids[i] = x.id
	}
	if err := q.InsertExceptionFindings(ctx, vulnsql.InsertExceptionFindingsParams{ExceptionID: excID, FindingIds: fids}); err != nil {
		return "", err
	}
	if err := q.TakeFindingsForException(ctx, vulnsql.TakeFindingsForExceptionParams{ExceptionID: excID, FindingIds: fids}); err != nil {
		return "", err
	}
	if err := r.openApproval(ctx, tx, q, excID, appID, score, worst, class); err != nil {
		return "", err
	}
	requestedAt := s.NowUTC()
	if err := q.InsertExceptionRequestedEvents(ctx, vulnsql.InsertExceptionRequestedEventsParams{FindingIds: fids, At: requestedAt,
		ActorID: sqlval.OptionalString(actor.MemberID), Note: "EV-" + fmt.Sprint(number) + ": " + core.Clip(r.reason, 300)}); err != nil {
		return "", err
	}
	if r.riskID != "" {
		if err := linkRisk(ctx, tx, actor, r.riskID, appID); err != nil {
			return "", err
		}
	}
	if err := vulnAudit(ctx, tx, actor, "devsecops.vuln_exception_requested", "vuln_exception", excID, vulnExceptionRequestedAudit{
		Number: number, Application: appID, Findings: len(list), Until: r.until.Format(time.DateOnly), Score: score}); err != nil {
		return "", err
	}
	return excID, nil
}

// openApproval apre la richiesta di approvazione dell'eccezione e la collega.
func (r *exceptionRequest) openApproval(ctx context.Context, tx pgx.Tx, q *vulnsql.Queries, excID, appID string, score int, worst string, class *deadlines.Class) error {
	el, err := r.s.Eng.Get(ctx, tx, asReader(r.actor.MemberID), appID)
	if err != nil {
		return err
	}
	label := "Eccezione per vulnerabilità"
	if r.kind == KindPlan {
		label = "Piano di rimedio"
	}
	cs := r.s.caseOf(ctx, tx, appID, r.kind, worst, 0)
	reqID, err := r.s.Ap.OpenSubjectWith(ctx, tx, r.actor, el, SubjectVulnException, PolicyVulnException, label, approval.Facts{Risk: &score, Extra: cs.Extra(class)})
	if err != nil {
		return err
	}
	if reqID == "" {
		return engine.InvalidCode("validation.devsecops.exception_no_policy", "approval", "nessuna politica di approvazione delle eccezioni: configurala in Configurazione → Regole delle vulnerabilità")
	}
	return q.SetExceptionApproval(ctx, vulnsql.SetExceptionApprovalParams{ID: excID, ApprovalRequestID: reqID})
}

func (s *Service) exceptionsByID(ctx context.Context, tx pgx.Tx, ids []string) ([]ExceptionView, error) {
	if len(ids) == 0 {
		return []ExceptionView{}, nil
	}
	return s.scanExceptions(ctx, tx, "where x.id = any($1::uuid[]) and "+exceptionAppVisible, "order by x.number", ids)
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
