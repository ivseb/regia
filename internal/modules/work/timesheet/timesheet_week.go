package timesheet

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/internal/timesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
)

// CopyWeek copia le ore della settimana precedente in quella indicata, solo nelle celle
// vuote e nei giorni scrivibili. Restituisce le registrazioni create e il numero di celle.
func (s *Service) CopyWeek(ctx context.Context, tx pgx.Tx, actor engine.Actor, weekS string) (*CellsResult, int, error) {
	week, err := parseWeek(weekS)
	if err != nil {
		return nil, 0, err
	}
	st, err := loadTimeSettings(ctx, tx)
	if err != nil {
		return nil, 0, err
	}
	q := timesql.New(tx)
	srcs, err := q.PreviousWeekCells(ctx, timesql.PreviousWeekCellsParams{MemberID: actor.MemberID, Week: week})
	if err != nil {
		return nil, 0, err
	}
	var cells []CellInput
	limit := calendar.Day(time.Now()).AddDate(0, 0, 1)
	for _, x := range srcs {
		d := week.AddDate(0, 0, int(x.Day))
		if d.After(limit) || checkOpen(ctx, tx, st, actor.MemberID, d) != nil {
			continue
		}
		has, err := q.CellLogExists(ctx, timesql.CellLogExistsParams{MemberID: actor.MemberID, ElementID: x.ElementID, WorkDate: d})
		if err != nil {
			return nil, 0, err
		}
		if has {
			continue
		}
		gone, err := q.ElementGone(ctx, x.ElementID)
		if err != nil {
			return nil, 0, err
		}
		if gone {
			continue
		}
		cells = append(cells, CellInput{Element: x.ElementID, Date: d.Format(time.DateOnly), Duration: fmt.Sprintf("%dm", x.Minutes)})
	}
	if len(cells) == 0 {
		return &CellsResult{Days: map[string]int{}}, 0, nil
	}
	res, err := s.SetCells(ctx, tx, actor, cells)
	return res, len(cells), err
}

// ---------------------------------------------------------------------------
// Invio e approvazione

// SubmitWeek invia la settimana al responsabile. Senza approvazione richiesta dal tenant
// non c'è nulla da inviare.
func (s *Service) SubmitWeek(ctx context.Context, tx pgx.Tx, actor engine.Actor, weekS string) (*Timesheet, error) {
	week, err := parseWeek(weekS)
	if err != nil {
		return nil, err
	}
	st, err := loadTimeSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	if !st.RequireApproval {
		return nil, engine.InvalidCode("validation.work.timesheet_no_approval", "week", "in questa organizzazione il timesheet non va approvato")
	}
	q := timesql.New(tx)
	total, err := q.WeekMinutes(ctx, timesql.WeekMinutesParams{MemberID: actor.MemberID, Week: week})
	if err != nil {
		return nil, err
	}
	if total == 0 {
		return nil, engine.InvalidCode("validation.work.week_empty", "week", "la settimana è vuota: non c'è niente da inviare")
	}
	cur, err := q.WeekStatus(ctx, timesql.WeekStatusParams{MemberID: actor.MemberID, Week: week})
	if err == nil && (cur == "submitted" || cur == "approved") {
		return nil, engine.InvalidCode("validation.work.week_already_submitted", "week", "la settimana è già stata inviata")
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err := q.SubmitWeekRow(ctx, timesql.SubmitWeekRowParams{MemberID: actor.MemberID, Week: week, Minutes: int32(total)}); err != nil {
		return nil, err
	}
	reqID, err := s.openRequest(ctx, tx, actor.MemberID, week.Format(time.DateOnly), true)
	if err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "timesheet.submit", EntityType: "member", EntityID: actor.MemberID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		submitAudit{Week: week.Format(time.DateOnly), Minutes: total, ApprovalRequestID: reqID}); err != nil {
		return nil, err
	}
	return s.GetTimesheet(ctx, tx, actor, week.Format(time.DateOnly), "")
}

// WithdrawWeek richiama una settimana inviata e non ancora decisa.
func (s *Service) WithdrawWeek(ctx context.Context, tx pgx.Tx, actor engine.Actor, weekS string) (*Timesheet, error) {
	week, err := parseWeek(weekS)
	if err != nil {
		return nil, err
	}
	removed, err := timesql.New(tx).WithdrawWeek(ctx, timesql.WithdrawWeekParams{MemberID: actor.MemberID, Week: week})
	if err != nil {
		return nil, err
	}
	if removed == 0 {
		return nil, engine.InvalidCode("validation.work.week_not_pending", "week", "la settimana non è in attesa di approvazione")
	}
	if err := closeRequests(ctx, tx, actor.MemberID, week.Format(time.DateOnly), "cancelled"); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "timesheet.withdraw", EntityType: "member", EntityID: actor.MemberID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, weekAudit{Week: week.Format(time.DateOnly)}); err != nil {
		return nil, err
	}
	return s.GetTimesheet(ctx, tx, actor, week.Format(time.DateOnly), "")
}

// DecideInput: approvare o respingere (con un motivo) la settimana di una persona.
type DecideInput struct {
	Member  string `json:"member"`
	Week    string `json:"week"`
	Approve bool   `json:"approve"`
	Comment string `json:"comment"`
}

// DecideWeek approva o respinge. Chi ha inviato non decide la propria settimana (separazione dei
// compiti). La decisione passa dal motore delle approvazioni, come dall'inbox: stesso passo, stesso
// esito, stesse notifiche.
func (s *Service) DecideWeek(ctx context.Context, tx pgx.Tx, actor engine.Actor, in DecideInput) (*Timesheet, error) {
	week, err := parseWeek(in.Week)
	if err != nil {
		return nil, err
	}
	own := in.Member == actor.MemberID
	if own && !engine.ActsAsAdmin(actor) {
		return nil, engine.InvalidCode("validation.work.own_timesheet", "member", "non puoi decidere il tuo stesso timesheet")
	}
	w := week.Format(time.DateOnly)
	q := timesql.New(tx)
	reqID, stepID, err := s.decidePending(ctx, tx, actor, in.Member, w)
	if err != nil {
		return nil, err
	}
	ok, err := mayDecideWeek(ctx, tx, actor, in.Member, w)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	comment := strings.TrimSpace(in.Comment)
	if !in.Approve && comment == "" {
		return nil, engine.Required("comment", "per respingere indica il motivo")
	}
	// Chi amministra l'organizzazione decide d'ufficio anche la propria settimana, con la motivazione
	// (engine/by_admin.go); la stessa motivazione passa al motore delle approvazioni.
	if own {
		if ctx, err = recordOwnDecision(ctx, tx, actor, in, w, comment); err != nil {
			return nil, err
		}
	}
	status := "approved"
	if !in.Approve {
		status = "rejected"
	}
	if s.Ap == nil {
		if err := s.applyDecision(ctx, tx, actor, in.Member, w, status, comment); err != nil {
			return nil, err
		}
		if err := closeRequests(ctx, tx, in.Member, w, status); err != nil {
			return nil, err
		}
		return s.GetTimesheet(ctx, tx, actor, w, in.Member)
	}
	if err := s.decideViaApprovals(ctx, tx, actor, q, in, reqID, stepID, comment); err != nil {
		return nil, err
	}
	return s.GetTimesheet(ctx, tx, actor, w, in.Member)
}

// decidePending verifica che la settimana sia inviata e restituisce la richiesta e il passo in attesa (aprendola se manca).
func (s *Service) decidePending(ctx context.Context, tx pgx.Tx, actor engine.Actor, member, w string) (string, string, error) {
	q := timesql.New(tx)
	submitted, err := q.WeekIsSubmitted(ctx, timesql.WeekIsSubmittedParams{MemberID: member, Week: w})
	if err != nil {
		return "", "", err
	}
	if !submitted {
		// Niente da decidere: se l'attore non può nemmeno vedere la persona, vale il divieto.
		if ok, err := canSeeMember(ctx, tx, actor, member); err != nil || !ok {
			return "", "", core.FirstErr(err, engine.ErrForbidden)
		}
		return "", "", engine.InvalidCode("validation.work.week_not_pending", "week", "la settimana non è in attesa di approvazione")
	}
	reqID, stepID, err := pendingStep(ctx, tx, member, w)
	if err != nil {
		return "", "", err
	}
	if reqID == "" {
		// Settimana inviata senza richiesta (non dovrebbe succedere dopo la migrazione 0074): si apre ora.
		if _, err := s.openRequest(ctx, tx, member, w, false); err != nil {
			return "", "", err
		}
		if reqID, stepID, err = pendingStep(ctx, tx, member, w); err != nil {
			return "", "", err
		}
	}
	return reqID, stepID, nil
}

// recordOwnDecision: chi amministra l'organizzazione decide d'ufficio anche la propria settimana, con la motivazione
// (engine/by_admin.go); la stessa motivazione passa al motore delle approvazioni tramite il contesto restituito.
func recordOwnDecision(ctx context.Context, tx pgx.Tx, actor engine.Actor, in DecideInput, w, comment string) (context.Context, error) {
	reason := comment
	if reason == "" {
		reason = engine.ByAdminReasonOf(ctx)
	}
	if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "timesheet.decide_own", InPlaceOf: "chi approva i timesheet",
		Reason: reason, NeedReason: true, Extra: map[string]any{"week": w, "approve": in.Approve}}); err != nil {
		return ctx, err
	}
	return engine.WithByAdminReason(ctx, reason), nil
}

// decideViaApprovals passa la decisione al motore delle approvazioni, aggiungendo chi amministra il tempo tra gli approvatori.
func (s *Service) decideViaApprovals(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *timesql.Queries, in DecideInput, reqID, stepID, comment string) error {
	if canAdminTime(actor) {
		// Gli amministratori del tempo decidono sempre, anche se sono diventati tali dopo l'invio.
		if err := q.AddStepApprover(ctx, timesql.AddStepApproverParams{StepID: stepID, MemberID: actor.MemberID}); err != nil {
			return err
		}
		if err := q.RefreshAssignees(ctx, reqID); err != nil {
			return err
		}
	}
	decision := "approved"
	if !in.Approve {
		decision = "rejected"
	}
	if err := s.Ap.Decide(ctx, tx, actor, stepID, approval.DecideInput{Decision: decision, Comment: comment}); err != nil {
		if errors.Is(err, approval.ErrNotPending) {
			return engine.InvalidCode("validation.work.week_not_pending", "week", "la settimana non è in attesa di approvazione")
		}
		return err
	}
	return nil
}

// ReopenWeek riapre una settimana approvata: torna in bozza, la persona corregge e la reinvia (una
// nuova approvazione). La riaprono chi amministra il tempo, chi l'ha approvata e chi decide le
// settimane della persona (mayReopen); il motivo e l'eventuale richiesta di correzione vanno nel
// registro.
func (s *Service) ReopenWeek(ctx context.Context, tx pgx.Tx, actor engine.Actor, member, weekS, reason string) error {
	week, err := parseWeek(weekS)
	if err != nil {
		return err
	}
	w := week.Format(time.DateOnly)
	if ok, err := mayReopen(ctx, tx, actor, member, w); err != nil || !ok {
		return core.FirstErr(err, engine.ErrForbidden)
	}
	asked, err := timesql.New(tx).ReopenWeekRow(ctx, timesql.ReopenWeekRowParams{MemberID: member, Week: w})
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := closeRequests(ctx, tx, member, w, "cancelled"); err != nil {
		return err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "timesheet.reopen", EntityType: "member", EntityID: member,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		reopenAudit{Week: w, Reason: strings.TrimSpace(reason), Request: asked}); err != nil {
		return err
	}
	return notify.TimesheetOutcome(ctx, tx, actor.MemberID, member, "reopened", w, strings.TrimSpace(reason))
}

// PendingWeek è una settimana in attesa della decisione dell'attore.
type PendingWeek struct {
	MemberID    string `json:"member_id"`
	Member      string `json:"member"`
	Week        string `json:"week"`
	Minutes     int    `json:"minutes"`
	SubmittedAt string `json:"submitted_at"`
	Capacity    int    `json:"capacity"`
	// Correction: settimana approvata di cui la persona chiede la correzione (il motivo), da
	// riaprire o lasciare chiusa. Vuoto: settimana inviata da approvare.
	Correction *string `json:"correction,omitempty"`
}

// PendingWeeks elenca le settimane inviate che l'attore può decidere: quelle in cui è tra gli
// approvatori scelti all'invio (direttamente o per delega) o, se amministra il tempo, tutte.
// È lo stesso insieme che il motore mostra in «Le mie approvazioni». Le proprie no, salvo a chi amministra
// l'organizzazione, che le decide d'ufficio (DecideWeek).
func (s *Service) PendingWeeks(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]PendingWeek, error) {
	q := timesql.New(tx)
	rows, err := q.PendingWeeks(ctx, timesql.PendingWeeksParams{MemberID: actor.MemberID, ActsAsAdmin: engine.ActsAsAdmin(actor), TimeAdmin: canAdminTime(actor)})
	if err != nil {
		return nil, err
	}
	out := make([]PendingWeek, len(rows))
	for i, r := range rows {
		out[i] = PendingWeek{MemberID: r.MemberID, Member: r.Member, Week: r.Week, Minutes: int(r.Minutes), SubmittedAt: r.SubmittedAt, Capacity: int(r.Capacity)}
	}
	// Le richieste di correzione delle settimane approvate che l'attore può riaprire.
	crow, err := q.PendingCorrections(ctx)
	if err != nil {
		return nil, err
	}
	asks := make([]PendingWeek, len(crow))
	for i, r := range crow {
		asks[i] = PendingWeek{MemberID: r.MemberID, Member: r.Member, Week: r.Week, Minutes: int(r.Minutes), SubmittedAt: r.SubmittedAt,
			Capacity: int(r.Capacity), Correction: r.Correction}
	}
	for _, p := range asks {
		if ok, err := mayReopen(ctx, tx, actor, p.MemberID, p.Week); err != nil {
			return nil, err
		} else if ok && (p.MemberID != actor.MemberID || engine.ActsAsAdmin(actor)) {
			out = append(out, p)
		}
	}
	return out, nil
}
