package vulns

import (
	"context"
	"errors"
	"fmt"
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

// Piani di rimedio e rinnovi delle eccezioni sulle vulnerabilità. Un piano di rimedio è un'eccezione che
// invece di accettare il rischio si impegna a tappe con una scadenza ciascuna; il rinnovo prolunga un'eccezione o un
// piano oltre la sua scadenza, un numero limitato di volte secondo la classe di deroga.

// classFor assegna la classe a una richiesta su un'applicazione.
func (s *Service) classFor(ctx context.Context, tx pgx.Tx, appID, kind, worst string, renewal int) (*deadlines.Class, error) {
	return deadlines.Assign(ctx, tx, s.caseOf(ctx, tx, appID, kind, worst, renewal))
}

// caseOf descrive la richiesta per le classi e per «Chi approva»: gravità, criticità dell'applicazione, tipo e rinnovo.
func (s *Service) caseOf(ctx context.Context, tx pgx.Tx, appID, kind, worst string, renewal int) deadlines.Case {
	// Senza riga o con un errore la criticità resta vuota: la classe si assegna comunque.
	crit, _ := vulnsql.New(tx).ApplicationCriticality(ctx, appID)
	c := deadlines.Case{Tipo: deadlines.VulnerabilityKind, Gravita: worst, Rinnovo: renewal}
	if kind == KindPlan {
		c.Tipo = deadlines.RemediationPlanKind
	}
	if crit != nil {
		c.Criticita = *crit
	}
	return c
}

type stepRow struct {
	action string
	due    time.Time
	owner  string
}

// checkSteps controlla le tappe di un piano: da una a venti, ciascuna con un'azione, una data tra oggi e la data
// obiettivo, un responsabile che esiste. Per le eccezioni semplici non ce ne devono essere.
func (s *Service) checkSteps(ctx context.Context, tx pgx.Tx, kind string, in []StepInput, until, today time.Time) ([]stepRow, error) {
	if kind != KindPlan {
		if len(in) > 0 {
			return nil, engine.InvalidCode("validation.waivers.steps_only_plan", "steps", "le tappe si indicano solo per un piano di rimedio")
		}
		return nil, nil
	}
	if len(in) == 0 || len(in) > 20 {
		return nil, engine.InvalidCode("validation.waivers.plan_steps", "steps", "un piano di rimedio ha da 1 a 20 tappe")
	}
	out := make([]stepRow, 0, len(in))
	for i, st := range in {
		action := core.Clip(strings.TrimSpace(st.Action), 500)
		if action == "" {
			return nil, engine.InvalidParams("validation.waivers.step_action", "steps", map[string]any{"step": i + 1}, "tappa %d: indica cosa si fa", i+1)
		}
		due, err := time.Parse(time.DateOnly, strings.TrimSpace(st.Due))
		if err != nil {
			return nil, engine.InvalidParams("validation.waivers.step_due", "steps", map[string]any{"step": i + 1}, "tappa %d: indica entro quando (AAAA-MM-GG)", i+1)
		}
		if due.Before(today) || due.After(until) {
			return nil, engine.InvalidParams("validation.waivers.step_due_range", "steps", map[string]any{"step": i + 1, "until": until.Format(time.DateOnly)},
				"tappa %d: la data sta tra oggi e la data obiettivo del piano (%s)", i+1, until.Format("02/01/2006"))
		}
		if o := strings.TrimSpace(st.Owner); o != "" {
			ok, err := vulnsql.New(tx).ApproverMemberExists(ctx, o)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, engine.NotFound("steps", "", "tappa %d: responsabile inesistente", i+1)
			}
		}
		out = append(out, stepRow{action: action, due: due, owner: strings.TrimSpace(st.Owner)})
	}
	return out, nil
}

func insertSteps(ctx context.Context, tx pgx.Tx, excID string, steps []stepRow) error {
	q := vulnsql.New(tx)
	for i, st := range steps {
		// Le tappe sono al più venti (checkSteps), quindi la posizione sta in un int32.
		if err := q.InsertRemediationStep(ctx, vulnsql.InsertRemediationStepParams{ID: db.NewID(), ExceptionID: excID, Ordinal: int32(i + 1),
			Action: st.action, Due: st.due, OwnerID: sqlval.OptionalString(st.owner)}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) stepsOf(ctx context.Context, tx pgx.Tx, excID string) ([]StepView, error) {
	rows, err := vulnsql.New(tx).RemediationSteps(ctx, excID)
	if err != nil {
		return nil, err
	}
	today := s.Today()
	out := make([]StepView, 0, len(rows))
	for _, r := range rows {
		out = append(out, StepView{ID: r.ID, Ordinal: int(r.Ordinal), Action: r.Action, Due: r.Due.Format(time.DateOnly),
			DaysLeft: int(r.Due.Sub(today).Hours() / 24), Late: !r.Done && r.Due.Before(today), OwnerID: r.OwnerID, Owner: r.Owner,
			Done: r.Done, DoneBy: r.DoneBy, DoneAt: r.DoneAt, Note: r.Note})
	}
	return out, nil
}

// StepDoneInput segna una tappa come fatta (o la riapre).
type StepDoneInput struct {
	Done *bool  `json:"done"` // default: fatta
	Note string `json:"note"`
}

// CompleteStep segna una tappa del piano come fatta, con una nota, o la riapre. Lo fa il responsabile della tappa,
// chi ha chiesto il piano, chi guida il team dell'applicazione o chi configura DevSecOps.
func (s *Service) CompleteStep(ctx context.Context, tx pgx.Tx, actor engine.Actor, stepID string, in StepDoneInput) (*ExceptionView, error) {
	q := vulnsql.New(tx)
	step, err := q.RemediationStepOwnership(ctx, stepID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	excID, appID, owner, requester, status := step.ExceptionID, step.ApplicationID, step.OwnerID, step.RequestedBy, step.Status
	allowed := core.CanConfigure(actor) || (owner != nil && *owner == actor.MemberID) || (requester != nil && *requester == actor.MemberID)
	if !allowed {
		leads, err := teamLeads(ctx, tx, appID)
		if err != nil {
			return nil, err
		}
		for _, l := range leads {
			allowed = allowed || l == actor.MemberID
		}
	}
	if !allowed {
		return nil, engine.ErrForbidden
	}
	if status != "approved" {
		return nil, engine.InvalidCode("validation.waivers.plan_not_active", "status", "le tappe si segnano quando il piano è in vigore")
	}
	done := in.Done == nil || *in.Done
	note := core.Clip(in.Note, 2000)
	if done {
		doneAt := s.NowUTC()
		err = q.MarkRemediationStepDone(ctx, vulnsql.MarkRemediationStepDoneParams{ID: stepID, DoneBy: sqlval.OptionalString(actor.MemberID), DoneAt: &doneAt, Note: note})
	} else {
		err = q.ReopenRemediationStep(ctx, vulnsql.ReopenRemediationStepParams{ID: stepID, Note: note})
	}
	if err != nil {
		return nil, err
	}
	if err := vulnAudit(ctx, tx, actor, "devsecops.vuln_plan_step", "vuln_exception", excID, vulnPlanStepAudit{Step: stepID, Done: done}); err != nil {
		return nil, err
	}
	v, err := s.exceptionsByID(ctx, tx, []string{excID})
	if err != nil || len(v) == 0 {
		return nil, err
	}
	return &v[0], nil
}

// NoticeLateSteps avvisa il responsabile delle tappe scadute e non fatte dei piani in vigore, una volta per tappa
// (chi non ha un responsabile avvisa chi ha chiesto il piano e chi risponde dell'applicazione). Restituisce quanti avvisi.
func (s *Service) NoticeLateSteps(ctx context.Context, tx pgx.Tx) (int, error) {
	q := vulnsql.New(tx)
	list, err := q.LateRemediationSteps(ctx, s.Today())
	if err != nil {
		return 0, err
	}
	for _, l := range list {
		noticeAt := s.NowUTC()
		if err := q.MarkRemediationStepLate(ctx, vulnsql.MarkRemediationStepLateParams{ID: l.ID, LateNoticeAt: &noticeAt}); err != nil {
			return 0, err
		}
		var members []string
		if l.OwnerID != nil {
			members = append(members, *l.OwnerID)
		} else {
			if l.RequestedBy != nil {
				members = append(members, *l.RequestedBy)
			}
			contacts, err := ApplicationContacts(ctx, tx, l.ApplicationID)
			if err != nil {
				return 0, err
			}
			members = append(members, contacts...)
		}
		if err := s.NotifyVuln(ctx, tx, l.ApplicationID, "", members, nil, vulnPlanStepLateNotice{Event: "vuln_plan_step_late",
			Exception: fmt.Sprintf("EV-%d", l.Number), Step: l.Ordinal, Due: l.Due.Format("02/01/2006")}); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}

// ---------------------------------------------------------------------------
// Rinnovo

// RenewInput chiede il rinnovo di un'eccezione o di un piano di rimedio approvato (o scaduto da poco).
type RenewInput struct {
	Reason       string      `json:"reason"`
	Until        string      `json:"until"`
	Compensating *string     `json:"compensating"`
	Steps        []StepInput `json:"steps"` // per un piano: le tappe nuove; senza, passano quelle non ancora fatte
}

// RenewException crea un'eccezione (o un piano) che rinnova quella indicata: stesse vulnerabilità ancora aperte,
// motivazione e scadenza nuove, approvazione secondo la classe. La precedente vale finché la nuova non è decisa e poi
// passa a «rinnovata». Si rinnova negli ultimi giorni di preavviso o fino a 30 giorni dopo la scadenza, fino al
// numero di rinnovi che la classe ammette.
func (s *Service) RenewException(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in RenewInput) (*ExceptionView, error) {
	if !CanAct(actor) {
		return nil, engine.ErrForbidden
	}
	if s.Ap == nil {
		return nil, engine.InvalidCode("validation.devsecops.approval_unavailable", "approval", "motore delle approvazioni non disponibile")
	}
	q := vulnsql.New(tx)
	old, err := q.ExceptionToRenew(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if old.Status != "approved" && old.Status != "expired" {
		return nil, engine.InvalidCode("validation.waivers.renew_stage", "status", "si rinnova un'eccezione in vigore o scaduta da poco")
	}
	r := &renewal{s: s, tx: tx, q: q, actor: actor, id: id, in: in, old: old, count: int(old.RenewalCount), score: 1, worst: "low"}
	maxDays, err := r.checkEligible(ctx)
	if err != nil {
		return nil, err
	}
	if err := r.parseInput(maxDays); err != nil {
		return nil, err
	}
	if err := r.collectFindings(ctx); err != nil {
		return nil, err
	}
	if err := r.collectSteps(ctx); err != nil {
		return nil, err
	}
	excID, number, err := r.insertRenewal(ctx)
	if err != nil {
		return nil, err
	}
	if err := r.openApproval(ctx, excID); err != nil {
		return nil, err
	}
	if err := r.record(ctx, excID, number); err != nil {
		return nil, err
	}
	v, err := s.exceptionsByID(ctx, tx, []string{excID})
	if err != nil || len(v) == 0 {
		return nil, err
	}
	return &v[0], nil
}

// renewal tiene i valori che i passi di un rinnovo si passano: l'eccezione di partenza, la classe, le date e le
// vulnerabilità ancora aperte.
type renewal struct {
	s        *Service
	tx       pgx.Tx
	q        *vulnsql.Queries
	actor    engine.Actor
	id       string
	in       RenewInput
	old      vulnsql.ExceptionToRenewRow
	count    int
	class    *deadlines.Class
	today    time.Time
	reason   string
	newUntil time.Time
	fids     []string
	score    int
	worst    string
	steps    []stepRow
}

// checkEligible verifica classe, numero di rinnovi, finestra di rinnovo e rinnovi già in corso; restituisce la
// durata massima ammessa.
func (r *renewal) checkEligible(ctx context.Context) (int, error) {
	pol, err := LoadVulnPolicy(ctx, r.tx)
	if err != nil {
		return 0, err
	}
	class, err := deadlines.ClassByID(ctx, r.tx, sqlval.Deref(r.old.WaiverClassID))
	if err != nil {
		return 0, err
	}
	if class == nil {
		// Un'eccezione di prima delle classi, o nessuna classe la riguardava: se adesso ce n'è una, vale dal rinnovo.
		worst, err := r.q.ExceptionWorstSeverity(ctx, r.id)
		if err != nil {
			return 0, err
		}
		if class, err = r.s.classFor(ctx, r.tx, r.old.ApplicationID, r.old.Kind, worst, r.count+1); err != nil {
			return 0, err
		}
	}
	r.class = class
	notice, maxDays := pol.ExceptionNoticeDays, pol.MaxExceptionDays
	var maxR *int
	if class != nil {
		notice, maxDays, maxR = class.NoticeDays, class.MaxDays, &class.MaxRenewals
	}
	if maxR != nil && r.count >= *maxR {
		return 0, engine.InvalidParams("validation.waivers.max_renewals", "renewal", map[string]any{"max": *maxR, "used": r.count},
			"questa classe ammette %d rinnovi: %d già usati", *maxR, r.count)
	}
	r.today = r.s.Today()
	if !CanRenew(int(r.old.Until.Sub(r.today).Hours()/24), notice, r.count, maxR) {
		return 0, engine.InvalidParams("validation.waivers.renew_window", "status", map[string]any{"notice": notice, "grace": deadlines.RenewGrace},
			"si rinnova negli ultimi %d giorni di validità o fino a %d giorni dopo la scadenza", notice, deadlines.RenewGrace)
	}
	pending, err := r.q.RenewalPending(ctx, r.id)
	if err != nil {
		return 0, err
	}
	if pending {
		return 0, engine.InvalidCode("validation.waivers.renew_pending", "status", "c'è già un rinnovo in corso")
	}
	return maxDays, nil
}

func (r *renewal) parseInput(maxDays int) error {
	r.reason = core.Clip(r.in.Reason, 4000)
	if r.reason == "" {
		return engine.Required("reason", "spiega perché si rinnova")
	}
	newUntil, err := time.Parse(time.DateOnly, strings.TrimSpace(r.in.Until))
	if err != nil {
		return engine.Required("until", "indica fino a quando vale il rinnovo (AAAA-MM-GG)")
	}
	if !newUntil.After(r.today) {
		return engine.InvalidCode("validation.devsecops.exception_until_past", "until", "la scadenza dell'eccezione deve essere futura")
	}
	if newUntil.After(r.today.AddDate(0, 0, maxDays)) {
		return engine.InvalidParams("validation.devsecops.exception_too_long", "until", map[string]any{"max": daysText(maxDays)}, "un'eccezione dura al massimo %s", daysText(maxDays))
	}
	r.newUntil = newUntil
	return nil
}

func (r *renewal) collectFindings(ctx context.Context) error {
	// Le vulnerabilità ancora da gestire: quelle già chiuse non servono più.
	rows, err := r.q.RenewableFindings(ctx, r.id)
	if err != nil {
		return err
	}
	for _, row := range rows {
		r.fids = append(r.fids, row.ID)
		if sevScore(row.Severity) >= r.score {
			r.worst = row.Severity
		}
		r.score = max(r.score, sevScore(row.Severity))
	}
	if len(r.fids) == 0 {
		return engine.InvalidCode("validation.waivers.renew_no_findings", "status", "tutte le vulnerabilità sono già state chiuse: non c'è nulla da rinnovare")
	}
	return nil
}

func (r *renewal) collectSteps(ctx context.Context) error {
	if r.old.Kind != KindPlan {
		return nil
	}
	if len(r.in.Steps) > 0 {
		steps, err := r.s.checkSteps(ctx, r.tx, r.old.Kind, r.in.Steps, r.newUntil, r.today)
		if err != nil {
			return err
		}
		r.steps = steps
		return nil
	}
	// Passano le tappe non ancora fatte, con la data portata dentro la nuova data obiettivo.
	srows, err := r.q.UnfinishedRemediationSteps(ctx, r.id)
	if err != nil {
		return err
	}
	for _, sr := range srows {
		st := stepRow{action: sr.Action, due: sr.Due, owner: sr.Owner}
		if st.due.Before(r.today) {
			st.due = r.today
		}
		if st.due.After(r.newUntil) {
			st.due = r.newUntil
		}
		r.steps = append(r.steps, st)
	}
	if len(r.steps) == 0 {
		return engine.InvalidCode("validation.waivers.plan_steps", "steps", "un piano di rimedio ha da 1 a 20 tappe")
	}
	return nil
}

// insertRenewal scrive la nuova eccezione con le sue vulnerabilità e tappe; restituisce identificativo e numero.
func (r *renewal) insertRenewal(ctx context.Context) (string, int32, error) {
	if err := core.Lock(ctx, r.tx, "dso/vulnexc"); err != nil {
		return "", 0, err
	}
	number, err := r.q.NextExceptionNumber(ctx)
	if err != nil {
		return "", 0, err
	}
	comp := r.old.Compensating
	if r.in.Compensating != nil {
		comp = core.Clip(*r.in.Compensating, 4000)
	}
	excID := db.NewID()
	var newClass *string
	if r.class != nil {
		newClass = &r.class.ID
	}
	if err := r.q.InsertRenewalException(ctx, vulnsql.InsertRenewalExceptionParams{ID: excID, Number: number, ApplicationID: r.old.ApplicationID, Reason: r.reason,
		Compensating: comp, Until: r.newUntil, RiskScore: int32(r.score), RiskElementID: r.old.RiskElementID, RequestedBy: sqlval.OptionalString(r.actor.MemberID),
		RequestedAt: r.s.NowUTC(), Kind: r.old.Kind, WaiverClassID: newClass, RenewalOf: r.id, RenewalCount: r.old.RenewalCount + 1}); err != nil {
		return "", 0, err
	}
	if err := r.q.InsertExceptionFindings(ctx, vulnsql.InsertExceptionFindingsParams{ExceptionID: excID, FindingIds: r.fids}); err != nil {
		return "", 0, err
	}
	if err := insertSteps(ctx, r.tx, excID, r.steps); err != nil {
		return "", 0, err
	}
	return excID, number, nil
}

func (r *renewal) openApproval(ctx context.Context, excID string) error {
	el, err := r.s.Eng.Get(ctx, r.tx, asReader(r.actor.MemberID), r.old.ApplicationID)
	if err != nil {
		return err
	}
	label := "Eccezione per vulnerabilità (rinnovo)"
	if r.old.Kind == KindPlan {
		label = "Piano di rimedio (rinnovo)"
	}
	cs := r.s.caseOf(ctx, r.tx, r.old.ApplicationID, r.old.Kind, r.worst, r.count+1)
	reqID, err := r.s.Ap.OpenSubjectWith(ctx, r.tx, r.actor, el, SubjectVulnException, PolicyVulnException, label, approval.Facts{Risk: &r.score, Extra: cs.Extra(r.class)})
	if err != nil {
		return err
	}
	if reqID == "" {
		return engine.InvalidCode("validation.devsecops.exception_no_policy", "approval", "nessuna politica di approvazione delle eccezioni: configurala in Configurazione → Regole delle vulnerabilità")
	}
	return r.q.SetExceptionApproval(ctx, vulnsql.SetExceptionApprovalParams{ID: excID, ApprovalRequestID: reqID})
}

func (r *renewal) record(ctx context.Context, excID string, number int32) error {
	if err := r.q.InsertExceptionRequestedEvents(ctx, vulnsql.InsertExceptionRequestedEventsParams{FindingIds: r.fids, At: r.s.NowUTC(),
		ActorID: sqlval.OptionalString(r.actor.MemberID), Note: "EV-" + fmt.Sprint(number) + ": rinnovo, " + core.Clip(r.reason, 300)}); err != nil {
		return err
	}
	return vulnAudit(ctx, r.tx, r.actor, "devsecops.vuln_exception_renewed", "vuln_exception", excID, vulnExceptionRenewedAudit{
		Number: number, RenewalOf: r.id, RenewalCount: r.old.RenewalCount + 1, Findings: len(r.fids), Until: r.newUntil.Format(time.DateOnly), Class: classKeyOf(r.class)})
}

func classKeyOf(c *deadlines.Class) string {
	if c == nil {
		return ""
	}
	return c.Key
}

// CanRenew dice se una deroga con daysLeft giorni davanti si può già rinnovare: dentro il preavviso e senza aver
// esaurito i rinnovi ammessi.
func CanRenew(daysLeft, notice, renewals int, max *int) bool {
	return deadlines.CanRenew(daysLeft, notice, renewals, max)
}
