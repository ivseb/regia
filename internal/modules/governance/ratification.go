package governance

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/audit"
)

// Ratifica in seduta delle decisioni prese fuori seduta. Un organo con ratify_offsession vede tornare alla
// seduta successiva i passi di approvazione che ha deciso fuori seduta (da un suo membro, per esempio la presidente
// con l'urgenza): la seduta li ratifica o no. La non ratifica non annulla nulla da sola: lascia un'attività, una
// notifica al richiedente e il fatto «ratification_denied» sull'elemento, e propone di rivedere la deroga.
//
// Qui sta il modello (cosa c'è da ratificare, come si registra la ratifica); il punto in agenda e l'esito della
// seduta li collega il composer dell'agenda (agenda.go) con OffSessionToRatify e RecordRatification.

// Esiti della ratifica.
const (
	Ratified    = "ratified"
	NotRatified = "not_ratified"
)

// RatifyStep è una decisione presa fuori seduta da ratificare.
type RatifyStep struct {
	StepID    string    `json:"step_id"`
	RequestID string    `json:"request_id"`
	Key       string    `json:"key"` // EV-n o DER-n della deroga o eccezione; vuoto per gli altri soggetti
	Label     string    `json:"label"`
	Decision  string    `json:"decision"`
	Comment   string    `json:"comment"`
	DecidedBy string    `json:"decided_by"`
	DecidedAt time.Time `json:"decided_at"`
}

// RatifyItem è un elemento con le decisioni fuori seduta da ratificare: un punto dell'ordine del giorno. Per le
// eccezioni sulle vulnerabilità l'elemento è l'applicazione, e Numbers porta i numeri EV-n.
type RatifyItem struct {
	ElementID    string       `json:"element_id"`
	ElementKey   string       `json:"element_key"`
	ElementTitle string       `json:"element_title"`
	Subject      string       `json:"subject"`
	Numbers      []string     `json:"numbers"`
	Steps        []RatifyStep `json:"steps"`
}

// OffSessionToRatify elenca, per elemento, le decisioni prese dall'organo fuori seduta (meeting_id nullo) e non
// ancora ratificate. Vuoto se l'organo non ratifica (ratify_offsession spento) o non c'è nulla.
func OffSessionToRatify(ctx context.Context, tx pgx.Tx, bodyID string) ([]RatifyItem, error) {
	rows, err := govsql.New(tx).OffSessionSteps(ctx, bodyID)
	if err != nil {
		return nil, err
	}
	var out []RatifyItem
	idx := map[string]int{}
	for _, r := range rows {
		st := RatifyStep{StepID: r.StepID, RequestID: r.RequestID, Key: r.ExceptionKey, Label: r.Stage, Decision: r.Decision,
			Comment: r.Comment, DecidedBy: r.DecidedBy, DecidedAt: r.DecidedAt}
		i, ok := idx[r.ElementID]
		if !ok {
			out = append(out, RatifyItem{ElementID: r.ElementID, ElementKey: r.ElementKey, ElementTitle: r.ElementTitle, Subject: r.Subject,
				Numbers: []string{}, Steps: []RatifyStep{}})
			i = len(out) - 1
			idx[r.ElementID] = i
		}
		if st.Key != "" && !slices.Contains(out[i].Numbers, st.Key) {
			out[i].Numbers = append(out[i].Numbers, st.Key)
		}
		out[i].Steps = append(out[i].Steps, st)
	}
	if out == nil {
		out = []RatifyItem{}
	}
	return out, nil
}

// RecordRatification registra l'esito della ratifica di un elemento in una seduta: segna i passi decisi fuori
// seduta dall'organo della seduta, scrive un'attività sull'elemento, avvisa chi aveva chiesto e scrive l'audit.
// «Non ratificata» non annulla nulla: lascia il fatto ratification_denied (che le regole possono leggere) e una
// notifica che propone di rivedere la deroga. È idempotente: se non c'è più nulla da ratificare non fa nulla.
func RecordRatification(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID, elementID, outcome, note string) error {
	if outcome != Ratified && outcome != NotRatified {
		return engine.InvalidValue("outcome", "l'esito della ratifica è «ratificata» o «non ratificata»")
	}
	q := govsql.New(tx)
	meeting, err := q.MeetingBody(ctx, meetingID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return engine.ErrNotFound
		}
		return err
	}
	bodyName := meeting.Name
	list, err := q.RatifySteps(ctx, govsql.RatifyStepsParams{MeetingID: meetingID, Outcome: &outcome, ElementID: elementID, BodyID: meeting.BodyID})
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return nil
	}
	steps := make([]string, len(list))
	var members []string
	label := ""
	for i, d := range list {
		steps[i], label = d.StepID, d.Stage
		if d.RequestedBy != nil && !slices.Contains(members, *d.RequestedBy) {
			members = append(members, *d.RequestedBy)
		}
	}
	if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "ratification", outcome,
		ratifyActivity{MeetingID: meetingID, Body: bodyName, Steps: len(list), Note: note}, nil); err != nil {
		return err
	}
	event := "ratified"
	if outcome == NotRatified {
		event = "not_ratified"
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindApproval, ElementID: elementID, ActorID: actor.MemberID, Members: members},
		ratifyNotice{Event: event, Stage: label, Body: bodyName, MeetingID: meetingID, Note: note}); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.ratification." + outcome, EntityType: "meeting", EntityID: meetingID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		ratifyAudit{ElementID: elementID, Outcome: outcome, Steps: steps, Note: note})
}

// ratifyActivity è il fatto che compare nella storia dell'elemento ratificato.
type ratifyActivity struct {
	MeetingID string `json:"meeting_id"`
	Body      string `json:"body"`
	Steps     int    `json:"steps"`
	Note      string `json:"note"`
}

// ratifyNotice è il contenuto dell'avviso a chi aveva chiesto la decisione.
type ratifyNotice struct {
	Event     string `json:"event"`
	Stage     string `json:"stage"`
	Body      string `json:"body"`
	MeetingID string `json:"meeting_id"`
	Note      string `json:"note"`
}

// ratifyAudit è ciò che il registro conserva della ratifica.
type ratifyAudit struct {
	ElementID string   `json:"element_id"`
	Outcome   string   `json:"outcome"`
	Steps     []string `json:"steps"`
	Note      string   `json:"note"`
}

// composeRatify è il compositore dell'ordine del giorno per la ratifica: alla convocazione di una seduta di un organo
// con ratify_offsession aggiunge un punto «Ratifica» per ogni elemento con decisioni prese fuori seduta e non ancora
// ratificate. Un elemento che è già all'ordine del giorno della seduta (per esempio da decidere) non ne ha un secondo:
// la seduta lo vede comunque, e la ratifica resta per la seduta successiva.
func (s *Service) composeRatify(ctx context.Context, tx pgx.Tx, _ engine.Actor, c ComposeContext) ([]AgendaPoint, error) {
	on, err := govsql.New(tx).BodyRatifies(ctx, c.BodyID)
	if err != nil || !on {
		return nil, err
	}
	items, err := OffSessionToRatify(ctx, tx, c.BodyID)
	if err != nil {
		return nil, err
	}
	out := make([]AgendaPoint, 0, len(items))
	for _, it := range items {
		out = append(out, AgendaPoint{ElementID: it.ElementID, Purpose: PurposeRatify})
	}
	return out, nil
}

// onRatifyDecision: l'esito del punto «Ratifica» segna le decisioni ratificate o no; il rinvio le lascia per la
// seduta successiva.
func (s *Service) onRatifyDecision(ctx context.Context, tx pgx.Tx, actor engine.Actor, d ItemDecision) error {
	switch d.Outcome {
	case "approved":
		return RecordRatification(ctx, tx, actor, d.MeetingID, d.ElementID, Ratified, d.Note)
	case "rejected":
		return RecordRatification(ctx, tx, actor, d.MeetingID, d.ElementID, NotRatified, d.Note)
	}
	return nil
}
