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
// (chi non ha un responsabile avvisa chi ha chiesto il piano e chi guida il team). Restituisce quanti avvisi.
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
			leads, err := teamLeads(ctx, tx, l.ApplicationID)
			if err != nil {
				return 0, err
			}
			members = append(members, leads...)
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
	appID, status, kind, compensating, until, count, classID, riskID := old.ApplicationID, old.Status, old.Kind, old.Compensating, old.Until, int(old.RenewalCount), old.WaiverClassID, old.RiskElementID
	if status != "approved" && status != "expired" {
		return nil, engine.InvalidCode("validation.waivers.renew_stage", "status", "si rinnova un'eccezione in vigore o scaduta da poco")
	}
	pol, err := LoadVulnPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	class, err := deadlines.ClassByID(ctx, tx, sqlval.Deref(classID))
	if err != nil {
		return nil, err
	}
	if class == nil {
		// Un'eccezione di prima delle classi, o nessuna classe la riguardava: se adesso ce n'è una, vale dal rinnovo.
		worst, err := q.ExceptionWorstSeverity(ctx, id)
		if err != nil {
			return nil, err
		}
		if class, err = s.classFor(ctx, tx, appID, kind, worst, count+1); err != nil {
			return nil, err
		}
	}
	notice, maxDays := pol.ExceptionNoticeDays, pol.MaxExceptionDays
	var maxR *int
	if class != nil {
		notice, maxDays, maxR = class.NoticeDays, class.MaxDays, &class.MaxRenewals
	}
	if maxR != nil && count >= *maxR {
		return nil, engine.InvalidParams("validation.waivers.max_renewals", "renewal", map[string]any{"max": *maxR, "used": count},
			"questa classe ammette %d rinnovi: %d già usati", *maxR, count)
	}
	today := s.Today()
	if !deadlines.CanRenew(int(until.Sub(today).Hours()/24), notice, count, maxR) {
		return nil, engine.InvalidParams("validation.waivers.renew_window", "status", map[string]any{"notice": notice, "grace": deadlines.RenewGrace},
			"si rinnova negli ultimi %d giorni di validità o fino a %d giorni dopo la scadenza", notice, deadlines.RenewGrace)
	}
	pending, err := q.RenewalPending(ctx, id)
	if err != nil {
		return nil, err
	}
	if pending {
		return nil, engine.InvalidCode("validation.waivers.renew_pending", "status", "c'è già un rinnovo in corso")
	}
	reason := core.Clip(in.Reason, 4000)
	if reason == "" {
		return nil, engine.Required("reason", "spiega perché si rinnova")
	}
	newUntil, err := time.Parse(time.DateOnly, strings.TrimSpace(in.Until))
	if err != nil {
		return nil, engine.Required("until", "indica fino a quando vale il rinnovo (AAAA-MM-GG)")
	}
	if !newUntil.After(today) {
		return nil, engine.InvalidCode("validation.devsecops.exception_until_past", "until", "la scadenza dell'eccezione deve essere futura")
	}
	if newUntil.After(today.AddDate(0, 0, maxDays)) {
		return nil, engine.InvalidParams("validation.devsecops.exception_too_long", "until", map[string]any{"max": daysText(maxDays)}, "un'eccezione dura al massimo %s", daysText(maxDays))
	}
	// Le vulnerabilità ancora da gestire: quelle già chiuse non servono più.
	rows, err := q.RenewableFindings(ctx, id)
	if err != nil {
		return nil, err
	}
	var fids []string
	score, worst := 1, "low"
	for _, r := range rows {
		fids = append(fids, r.ID)
		if sevScore(r.Severity) >= score {
			worst = r.Severity
		}
		score = max(score, sevScore(r.Severity))
	}
	if len(fids) == 0 {
		return nil, engine.InvalidCode("validation.waivers.renew_no_findings", "status", "tutte le vulnerabilità sono già state chiuse: non c'è nulla da rinnovare")
	}
	var steps []stepRow
	if kind == KindPlan {
		if len(in.Steps) > 0 {
			if steps, err = s.checkSteps(ctx, tx, kind, in.Steps, newUntil, today); err != nil {
				return nil, err
			}
		} else {
			// Passano le tappe non ancora fatte, con la data portata dentro la nuova data obiettivo.
			srows, err := q.UnfinishedRemediationSteps(ctx, id)
			if err != nil {
				return nil, err
			}
			for _, sr := range srows {
				r := stepRow{action: sr.Action, due: sr.Due, owner: sr.Owner}
				if r.due.Before(today) {
					r.due = today
				}
				if r.due.After(newUntil) {
					r.due = newUntil
				}
				steps = append(steps, r)
			}
			if len(steps) == 0 {
				return nil, engine.InvalidCode("validation.waivers.plan_steps", "steps", "un piano di rimedio ha da 1 a 20 tappe")
			}
		}
	}
	if err := core.Lock(ctx, tx, "dso/vulnexc"); err != nil {
		return nil, err
	}
	number, err := q.NextExceptionNumber(ctx)
	if err != nil {
		return nil, err
	}
	comp := compensating
	if in.Compensating != nil {
		comp = core.Clip(*in.Compensating, 4000)
	}
	excID := db.NewID()
	var newClass *string
	if class != nil {
		newClass = &class.ID
	}
	if err := q.InsertRenewalException(ctx, vulnsql.InsertRenewalExceptionParams{ID: excID, Number: number, ApplicationID: appID, Reason: reason,
		Compensating: comp, Until: newUntil, RiskScore: int32(score), RiskElementID: riskID, RequestedBy: sqlval.OptionalString(actor.MemberID),
		RequestedAt: s.NowUTC(), Kind: kind, WaiverClassID: newClass, RenewalOf: id, RenewalCount: old.RenewalCount + 1}); err != nil {
		return nil, err
	}
	if err := q.InsertExceptionFindings(ctx, vulnsql.InsertExceptionFindingsParams{ExceptionID: excID, FindingIds: fids}); err != nil {
		return nil, err
	}
	if err := insertSteps(ctx, tx, excID, steps); err != nil {
		return nil, err
	}
	el, err := s.Eng.Get(ctx, tx, asReader(actor.MemberID), appID)
	if err != nil {
		return nil, err
	}
	label := "Eccezione per vulnerabilità (rinnovo)"
	if kind == KindPlan {
		label = "Piano di rimedio (rinnovo)"
	}
	cs := s.caseOf(ctx, tx, appID, kind, worst, count+1)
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
	if err := q.InsertExceptionRequestedEvents(ctx, vulnsql.InsertExceptionRequestedEventsParams{FindingIds: fids, At: s.NowUTC(),
		ActorID: sqlval.OptionalString(actor.MemberID), Note: "EV-" + fmt.Sprint(number) + ": rinnovo, " + core.Clip(reason, 300)}); err != nil {
		return nil, err
	}
	if err := vulnAudit(ctx, tx, actor, "devsecops.vuln_exception_renewed", "vuln_exception", excID, vulnExceptionRenewedAudit{
		Number: number, RenewalOf: id, RenewalCount: old.RenewalCount + 1, Findings: len(fids), Until: newUntil.Format(time.DateOnly), Class: classKeyOf(class)}); err != nil {
		return nil, err
	}
	v, err := s.exceptionsByID(ctx, tx, []string{excID})
	if err != nil || len(v) == 0 {
		return nil, err
	}
	return &v[0], nil
}

func classKeyOf(c *deadlines.Class) string {
	if c == nil {
		return ""
	}
	return c.Key
}
