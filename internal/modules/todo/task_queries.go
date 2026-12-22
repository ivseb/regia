package todo

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/todo/internal/todosql"
	"regia/internal/platform/sqlval"
)

// Risks dà le voci di «Da fare» sui rischi che spettano alla persona: da valutare, da trattare, trattamento in
// ritardo o revisione scaduta. L'accettazione del rischio residuo è delle decisioni e qui non compare. Lista
// vuota senza membro o senza element.read.
func Risks(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Item, error) {
	if actor.MemberID == "" || !actor.Has("element.read") {
		return nil, nil
	}
	rows, err := todosql.New(tx).RiskItems(ctx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	today := time.Now().UTC().Format(time.DateOnly)
	var out []Item
	for _, r := range rows {
		if it, ok := riskItem(r, today); ok {
			out = append(out, it)
		}
	}
	return out, nil
}

// riskItem decide se un rischio entra in «Da fare» e con quale voce; l'accettazione la decidono gli
// approvatori («Decisioni»), quindi non compare qui.
func riskItem(r todosql.RiskItemsRow, today string) (Item, bool) {
	day := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.Format(time.DateOnly)
	}
	if r.AcceptanceStage == "pending" || r.Category == "done" || r.Category == "cancelled" {
		return Item{}, false
	}
	it := Item{ID: r.ID, Key: sqlval.Deref(r.Ref), Title: r.Title, State: r.Phase}
	ph := strings.ToLower(r.Phase)
	created, updated := r.CreatedAt, r.UpdatedAt
	switch {
	case r.Category == "todo":
		// Appena segnalato: lo valutano il titolare e il comitato.
		it.Kind, it.By = "risk_assess", r.Reporter
		it.Since = &created
	case r.Treatment == nil || ph == "valutato":
		it.Kind = "risk_treat"
		it.Since = &updated
	case r.TreatmentDue != nil && day(r.TreatmentDue) < today && ph == "in trattamento":
		it.Kind, it.Due, it.Late = "risk_treatment_late", day(r.TreatmentDue), true
	case r.ReviewDue != nil && day(r.ReviewDue) <= today:
		it.Kind, it.Due, it.Late = "risk_review", day(r.ReviewDue), day(r.ReviewDue) < today
	default:
		return Item{}, false
	}
	// Il comitato valuta i rischi nuovi; il resto è del titolare, o del comitato finché non c'è.
	if !r.IsOwner && !(r.IsCommittee && (it.Kind == "risk_assess" || !r.HasOwner)) {
		return Item{}, false
	}
	return it, true
}

// QuietWindowDays: una finestra di seduta senza prenotazioni entra in «Da fare» solo quando mancano meno
// di questi giorni; prima è rumore. Le finestre ancora quiete si contano in una riga.
const QuietWindowDays = 3

// Meetings dà le voci di «Da fare» sulle sedute (da approvare, verbale da scrivere, sedute in arrivo) e le
// proposte del comitato; il secondo valore conta le finestre senza prenotazioni ancora quiete (vedi
// QuietWindowDays), che non diventano voci.
func Meetings(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Item, int, error) {
	if actor.MemberID == "" || !actor.Has("element.read") {
		return nil, 0, nil
	}
	rows, err := todosql.New(tx).MeetingItems(ctx, actor.MemberID)
	if err != nil {
		return nil, 0, err
	}
	now := time.Now()
	quiet := 0
	var out []Item
	for _, r := range rows {
		it, kind := meetingItem(r, now)
		switch kind {
		case meetingSkip:
		case meetingQuiet:
			quiet++
		default:
			out = append(out, it)
		}
	}
	props, err := CommitteeProposals(ctx, tx, actor)
	return append(props, out...), quiet, err
}

// Esiti della classificazione di una seduta: voce da mostrare, da ignorare o finestra ancora quieta.
const (
	meetingShow = iota
	meetingSkip
	meetingQuiet
)

// meetingItem trasforma una seduta nella voce di «Da fare» che le spetta.
func meetingItem(r todosql.MeetingItemsRow, now time.Time) (Item, int) {
	it := Item{ID: r.ID, Title: r.Title, Context: r.Body, State: r.Status, Due: r.ScheduledAt.UTC().Format(time.RFC3339)}
	if it.Title == "" {
		it.Title = r.Body
	}
	var since *time.Time
	if r.HeldAt != nil {
		h := *r.HeldAt
		since = &h
	}
	switch {
	case r.Status == "held" && r.IsChair:
		it.Kind, it.Since, it.Due = "meeting_approve", since, ""
	case r.Status == "held" && !r.HasMinutes:
		it.Kind, it.Since, it.Due = "meeting_minutes", since, ""
	case r.Status == "held":
		return it, meetingSkip // il verbale è scritto: tocca al presidente
	case r.ScheduledAt.Before(now):
		// La data è passata e la seduta non risulta svolta: presenze, decisioni, poi il verbale.
		it.Kind, it.Late = "meeting_record", true
	case r.Own == 0 && r.Status == "planned" && r.ScheduledAt.After(now.AddDate(0, 0, QuietWindowDays)):
		// Finestra pubblicata, senza prenotazioni né punti messi da una persona, ancora lontana: una riga sola
		// in «Da fare». Anche se il sistema ha già composto l'ordine del giorno, non c'è niente da convocare.
		return it, meetingQuiet
	case r.Items == 0:
		it.Kind = "meeting_agenda"
	case r.Status == "planned":
		it.Kind = "meeting_convene"
	default:
		return it, meetingSkip
	}
	return it, meetingShow
}

// CommitteeProposals: le richieste proposte a un organo di cui sono segretario (o presidente, se
// manca il segretario) e che attendono di essere messe all'ordine del giorno. Sparisce quando il punto
// è aggiunto o la proposta è respinta.
func CommitteeProposals(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Item, error) {
	rows, err := todosql.New(tx).CommitteeProposals(ctx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, r := range rows {
		since := r.CreatedAt
		out = append(out, Item{Kind: "meeting_proposal", ID: r.ID, Key: sqlval.Deref(r.Ref), Title: r.Title, Context: r.Body, ContextID: r.NextMeetingID, Due: r.NextMeetingAt,
			Note: r.Ask, By: r.ProposedBy, Since: &since})
	}
	return out, nil
}

// ProjectToSetUp: il progetto nato dalla richiesta, se è ancora da impostare (in pianificazione,
// senza PM o senza piano). Finché è così «Avvia l'esecuzione» della richiesta è prematuro: il passo
// giusto è impostare il progetto.
func ProjectToSetUp(ctx context.Context, tx pgx.Tx, requestID string) (*Item, error) {
	p, err := todosql.New(tx).ProjectToSetUp(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &Item{ContextID: p.ID, ContextKey: sqlval.Deref(p.Ref), Context: p.Title}, nil
}

// ProjectOfRequest: il progetto nato dalla richiesta, se c'è ed è ancora aperto. Quando c'è, l'esecuzione
// si avvia sul progetto e la richiesta «avanza con il progetto» (project_follow).
func ProjectOfRequest(ctx context.Context, tx pgx.Tx, requestID string) (*Item, error) {
	p, err := todosql.New(tx).ProjectOfRequest(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &Item{ContextID: p.ID, ContextKey: sqlval.Deref(p.Ref), Context: p.Title}, nil
}
