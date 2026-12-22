package timesheet

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/modules/work/internal/timesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Timesheet nel motore delle approvazioni.
//
// La settimana inviata apre una richiesta con soggetto «timesheet» (migrazione 0074): senza
// elemento, con un solo passo il cui insieme di approvatori (approval_step_members) basta che
// ne decida uno. Compare in «Le mie approvazioni» (e vale la delega a tempo) e si decide da lì
// o dal timesheet con lo stesso effetto: l'esito arriva a closeTimesheet.
//
// Regola di transizione: gli approvatori si scelgono all'invio con le regole del tempo di quel
// momento (responsabile del team, persona scelta, amministratori del tempo) e restano quelli. Se
// l'organizzazione cambia chi approva, le settimane già inviate non si spostano: per le nuove
// vale la nuova regola. Gli amministratori del tempo possono sempre decidere: se non sono
// nell'insieme vi si aggiungono al momento di decidere dal timesheet.

// SubjectTimesheet è il soggetto delle richieste di approvazione di una settimana di timesheet.
const SubjectTimesheet = "timesheet"

// UseApprovals collega il timesheet al motore delle approvazioni: la reazione all'esito e la
// separazione dei compiti (nessuno decide la propria settimana). Senza, la decisione dal
// timesheet resta quella diretta, senza richiesta da decidere dall'inbox.
func (s *Service) UseApprovals(ap *approval.Service) {
	if ap == nil {
		return
	}
	s.Ap = ap
	ap.OnClose(SubjectTimesheet, s.closeTimesheet)
	ap.SeparateRequester(SubjectTimesheet)
}

// approverPool: chi può decidere la settimana della persona, secondo le regole del tempo.
func approverPool(ctx context.Context, tx pgx.Tx, st TimeSettings, memberID string) ([]string, error) {
	return timesql.New(tx).ApproverPool(ctx, timesql.ApproverPoolParams{MemberID: memberID, Mode: st.ApproverMode, ApproverID: st.ApproverID})
}

// openRequest apre la richiesta di approvazione della settimana inviata e avvisa chi approva.
func (s *Service) openRequest(ctx context.Context, tx pgx.Tx, memberID, week string, notifyApprovers bool) (string, error) {
	st, err := loadTimeSettings(ctx, tx)
	if err != nil {
		return "", err
	}
	pool, err := approverPool(ctx, tx, st, memberID)
	if err != nil {
		return "", err
	}
	q := timesql.New(tx)
	reqID, err := q.OpenTimesheetRequest(ctx, timesql.OpenTimesheetRequestParams{MemberID: memberID, Week: week, Approvers: pool})
	if err != nil {
		return "", err
	}
	if !notifyApprovers {
		return reqID, nil
	}
	name, err := q.MemberNameByID(ctx, memberID)
	if err != nil {
		return "", err
	}
	return reqID, notify.TimesheetSubmitted(ctx, tx, memberID, name, week, reqID, pool)
}

// closeRequests chiude la richiesta aperta della settimana (status: cancelled, approved, rejected)
// e toglie gli assegnatari dall'inbox.
func closeRequests(ctx context.Context, tx pgx.Tx, memberID, week, status string) error {
	q := timesql.New(tx)
	ids, err := q.CloseTimesheetRequests(ctx, timesql.CloseTimesheetRequestsParams{Status: status, MemberID: memberID, Week: week})
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := q.SkipPendingSteps(ctx, id); err != nil {
			return err
		}
		if err := q.RefreshAssignees(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// pendingStep: il passo da decidere della richiesta aperta della settimana ("" se non c'è).
func pendingStep(ctx context.Context, tx pgx.Tx, memberID, week string) (reqID, stepID string, err error) {
	r, err := timesql.New(tx).PendingStep(ctx, timesql.PendingStepParams{MemberID: memberID, Week: week})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil
	}
	return r.RequestID, r.StepID, err
}

// isRequestApprover: l'attore è tra gli approvatori della richiesta aperta della settimana (week
// vuota: di una qualsiasi settimana della persona, anche già decisa), direttamente o per delega.
func isRequestApprover(ctx context.Context, tx pgx.Tx, actor, memberID, week string) (bool, error) {
	return timesql.New(tx).IsRequestApprover(ctx, timesql.IsRequestApproverParams{Actor: actor, MemberID: memberID, Week: sqlval.OptionalString(week)})
}

// mayDecideWeek: chi può approvare o respingere la settimana inviata.
func mayDecideWeek(ctx context.Context, tx pgx.Tx, actor engine.Actor, memberID, week string) (bool, error) {
	if actor.MemberID == memberID {
		return engine.ActsAsAdmin(actor), nil // la propria: solo d'ufficio, da amministratore
	}
	if canAdminTime(actor) {
		return true, nil
	}
	return isRequestApprover(ctx, tx, actor.MemberID, memberID, week)
}

// closeTimesheet applica l'esito della richiesta alla settimana: è la reazione del motore, anche
// quando si decide dall'inbox. Il rinvio non esiste per il timesheet.
func (s *Service) closeTimesheet(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, outcome, comment string) error {
	ts, err := timesql.New(tx).TimesheetOfRequest(ctx, requestID)
	if err != nil {
		return err
	}
	member, week := ts.MemberID, ts.Week
	status := "approved"
	switch outcome {
	case "rejected":
		status = "rejected"
	case "deferred":
		return engine.InvalidCode("validation.work.timesheet_no_defer", "decision", "il timesheet si approva o si respinge: non si rimanda")
	}
	return s.applyDecision(ctx, tx, actor, member, week, status, comment)
}

// applyDecision scrive l'esito sulla settimana inviata, lo registra e avvisa la persona.
func (s *Service) applyDecision(ctx context.Context, tx pgx.Tx, actor engine.Actor, member, week, status, comment string) error {
	changed, err := timesql.New(tx).ApplyDecision(ctx, timesql.ApplyDecisionParams{Status: status, DecidedBy: actor.MemberID,
		Comment: sqlval.OptionalString(comment), MemberID: member, Week: week})
	if err != nil {
		return err
	}
	if changed == 0 {
		return engine.InvalidCode("validation.work.week_not_pending", "week", "la settimana non è in attesa di approvazione")
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "timesheet." + status, EntityType: "member", EntityID: member,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, decisionAudit{Week: week, Comment: comment}); err != nil {
		return err
	}
	return notify.TimesheetOutcome(ctx, tx, actor.MemberID, member, status, week, comment)
}
