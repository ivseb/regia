package governance

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Correzioni della seduta.
//
// Una seduta spostata o annullata lo dice nella storia delle richieste all'ordine del giorno.
//
// Una decisione registrata per errore si corregge, sempre con la motivazione:
//   - a seduta svolta, prima dell'approvazione del verbale, il presidente o il segretario (gli stessi
//     che registrano le decisioni) cambiano la decisione del punto. Il passo di approvazione si riapre
//     (approval.Service.ReopenStep: se la decisione aveva chiuso la richiesta, la richiesta torna in
//     attesa e l'elemento nella fase dell'approvazione) e si decide di nuovo con l'esito giusto. Il
//     punto cambia e la correzione resta come storia (meeting_decision_corrections, «correction»);
//   - dopo l'approvazione del verbale la seduta è immutabile (meetings_immutable): il verbale e il punto
//     non cambiano. Il presidente registra una rettifica, un atto nuovo che rimanda alla decisione
//     corretta («rectification»), con gli stessi effetti sull'approvazione. La seduta la mostra accanto
//     al punto.

// Correction è una correzione o una rettifica di una decisione.
type Correction struct {
	Kind           string    `json:"kind"` // correction | rectification
	FromOutcome    string    `json:"from_outcome"`
	FromNote       *string   `json:"from_note"`
	FromConditions *string   `json:"from_conditions"`
	Outcome        string    `json:"outcome"`
	Note           *string   `json:"note"`
	Conditions     *string   `json:"conditions"`
	Reason         string    `json:"reason"`
	By             *string   `json:"by"`
	At             time.Time `json:"at"`
}

// fillCorrections aggiunge ai punti le loro correzioni e rettifiche.
func fillCorrections(ctx context.Context, tx pgx.Tx, m *Meeting) error {
	rows, err := govsql.New(tx).ItemCorrections(ctx, m.ID)
	if err != nil {
		return err
	}
	byElement := map[string][]Correction{}
	for _, r := range rows {
		byElement[r.ElementID] = append(byElement[r.ElementID], Correction{Kind: r.Kind, FromOutcome: r.FromOutcome, FromNote: r.FromNote,
			FromConditions: r.FromConditions, Outcome: r.Outcome, Note: r.Note, Conditions: r.Conditions, Reason: r.Reason, By: r.By, At: r.At})
	}
	for i := range m.Items {
		m.Items[i].Corrections = byElement[m.Items[i].ElementID]
		if m.Items[i].Corrections == nil {
			m.Items[i].Corrections = []Correction{}
		}
	}
	return nil
}

// check valida la decisione: esito ammesso, condizioni per l'approvazione con condizioni, motivazione
// per il rifiuto e il rinvio.
func (in *DecisionInput) check() error {
	if _, ok := Outcomes[in.Decision]; !ok {
		return engine.InvalidValue("decision", "decisione non valida")
	}
	in.Note, in.Conditions = strings.TrimSpace(in.Note), strings.TrimSpace(in.Conditions)
	switch in.Decision {
	case "approved_with_conditions":
		if in.Conditions == "" {
			lines := []string{}
			for _, c := range in.ConditionItems {
				if t := strings.TrimSpace(c.Text); t != "" {
					lines = append(lines, t)
				}
			}
			in.Conditions = strings.Join(lines, "\n")
		}
		if in.Conditions == "" {
			return engine.Required("conditions", "indica le condizioni dell'approvazione")
		}
	case "rejected", "deferred":
		if in.Note == "" {
			return engine.InvalidCode("validation.reason_required", "note", "serve una motivazione")
		}
	default:
		in.Conditions, in.ConditionItems = "", nil
	}
	return nil
}

// CorrectionInput è la decisione giusta con il perché della correzione.
type CorrectionInput struct {
	DecisionInput
	Reason string `json:"reason"`
}

// CorrectDecision corregge (prima del verbale) o rettifica (dopo) la decisione su un punto (vedi sopra).
func (s *Service) CorrectDecision(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, ref string, in CorrectionInput) (*Meeting, error) {
	m, err := s.head(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	kind := "correction"
	switch m.Status {
	case Held:
	case Minuted:
		kind = "rectification"
	default:
		return nil, engine.InvalidParams("validation.governance.correct_status", "status", map[string]any{"status": StatusNames[m.Status]},
			"la seduta è %s: non ci sono decisioni da correggere", StatusNames[m.Status])
	}
	if !m.CanCorrect {
		return nil, engine.ErrForbidden
	}
	if err := s.checkCorrectionReason(ctx, tx, actor, m, kind, &in); err != nil {
		return nil, err
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	if err := s.fill(ctx, tx, m); err != nil {
		return nil, err
	}
	// A seduta svolta vale la regola di sempre; la rettifica è un atto del presidente sulla seduta
	// già verbalizzata, con il quorum di allora.
	if kind == "correction" && in.Decision != "informational" && !m.Quorum.Reached {
		return nil, engine.InvalidParams("validation.governance.quorum_missing", "quorum", map[string]any{"present": m.Quorum.Present, "required": m.Quorum.Required},
			"quorum non raggiunto: presenti %d votanti su %d richiesti", m.Quorum.Present, m.Quorum.Required)
	}
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	q := govsql.New(tx)
	prev, err := lockPreviousDecision(ctx, q, m, el, id, kind)
	if err != nil {
		return nil, err
	}
	if *prev.outcome == in.Decision && sqlval.Deref(prev.note) == in.Note && sqlval.Deref(prev.conditions) == in.Conditions && len(in.ConditionItems) == 0 {
		return nil, engine.InvalidCode("validation.governance.correct_same", "decision", "la decisione è la stessa: cambia l'esito, la nota o le condizioni")
	}
	newStep, err := s.redecideStep(ctx, tx, q, actor, m, el, id, in, prev.stepID)
	if err != nil {
		return nil, err
	}
	if err := s.writeCorrection(ctx, tx, q, actor, m, el, id, kind, in, prev, newStep); err != nil {
		return nil, err
	}
	return s.Meeting(ctx, tx, actor, id)
}

// checkCorrectionReason esige la motivazione e registra l'atto d'ufficio di chi amministra al posto di chi presiede (engine/by_admin.go).
func (s *Service) checkCorrectionReason(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting, kind string, in *CorrectionInput) error {
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" {
		return engine.Required("reason", "scrivi perché correggi la decisione: resta nella storia")
	}
	if len([]rune(in.Reason)) > 2000 {
		return engine.TooLong("reason", 2000, "motivazione troppo lunga")
	}
	if m.ByAdmin || (kind == "rectification" && (m.ChairID == nil || *m.ChairID != actor.MemberID)) {
		return engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "meeting.correct", InPlaceOf: m.Officers, Members: m.officers(),
			Reason: in.Reason, NeedReason: true, Extra: map[string]any{"meeting_id": m.ID, "body": m.Body, "kind": kind}})
	}
	return nil
}

// previousDecision è la decisione in vigore sul punto prima della correzione.
type previousDecision struct {
	outcome    *string
	note       *string
	conditions *string
	stepID     *string
}

// lockPreviousDecision blocca il punto e legge la decisione da correggere; dopo il verbale vale l'ultima rettifica, se c'è.
func lockPreviousDecision(ctx context.Context, q *govsql.Queries, m *Meeting, el *engine.Element, id, kind string) (previousDecision, error) {
	locked, err := q.LockItemDecision(ctx, govsql.LockItemDecisionParams{MeetingID: id, ElementID: el.ID})
	prev := previousDecision{outcome: locked.Outcome, note: locked.Note, conditions: locked.Conditions, stepID: locked.StepID}
	if errors.Is(err, pgx.ErrNoRows) {
		return prev, engine.InvalidParams("validation.governance.agenda_item_absent", "element", map[string]any{"key": el.Key}, "%s non è all'ordine del giorno", el.Key)
	}
	if err != nil {
		return prev, err
	}
	if prev.outcome == nil {
		return prev, engine.InvalidParams("validation.governance.correct_undecided", "element", map[string]any{"key": el.Key},
			"%s non è ancora stato deciso: registra la decisione", el.Key)
	}
	for _, it := range m.Items {
		if it.ElementID != el.ID || len(it.Corrections) == 0 || kind != "rectification" {
			continue
		}
		last := it.Corrections[len(it.Corrections)-1]
		prev.outcome, prev.note, prev.conditions = &last.Outcome, last.Note, last.Conditions
		if prev.stepID, err = q.LastCorrectionStep(ctx, govsql.LastCorrectionStepParams{MeetingID: id, ElementID: el.ID}); err != nil {
			return prev, err
		}
	}
	return prev, nil
}

// redecideStep riapre il passo deciso per errore e chiude quello nuovo dell'organo con la decisione giusta; restituisce il nuovo passo, se c'è.
func (s *Service) redecideStep(ctx context.Context, tx pgx.Tx, q *govsql.Queries, actor engine.Actor, m *Meeting, el *engine.Element, id string, in CorrectionInput, stepID *string) (*string, error) {
	// Il passo deciso per errore torna in attesa (anche la richiesta e la fase, se l'aveva chiusa).
	if stepID != nil {
		if err := s.approvals.ReopenStep(ctx, tx, actor, *stepID, in.Reason); err != nil {
			return nil, err
		}
	}
	// La decisione giusta chiude il passo dell'organo, come una decisione in seduta.
	var newStep *string
	if in.Decision != "informational" {
		step, err := q.OpenBodyStep(ctx, govsql.OpenBodyStepParams{ElementID: &el.ID, BodyID: &m.BodyID})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if err == nil {
			newStep = &step
		}
		if newStep != nil {
			if err := s.approvals.Decide(ctx, tx, actor, *newStep, approval.DecideInput{
				Decision: in.Decision, Comment: in.Note, Conditions: in.Conditions, ConditionItems: in.ConditionItems, MeetingID: id,
			}); err != nil {
				return nil, err
			}
		}
	}
	return newStep, nil
}

// writeCorrection scrive la correzione, la storia dell'elemento e il registro.
func (s *Service) writeCorrection(ctx context.Context, tx pgx.Tx, q *govsql.Queries, actor engine.Actor, m *Meeting, el *engine.Element, id, kind string, in CorrectionInput, prev previousDecision, newStep *string) error {
	if kind == "correction" {
		if err := q.SetItemDecision(ctx, govsql.SetItemDecisionParams{MeetingID: id, ElementID: el.ID, Outcome: &in.Decision,
			Note: sqlval.OptionalString(in.Note), Conditions: sqlval.OptionalString(in.Conditions), DecidedBy: actor.MemberID, StepID: newStep}); err != nil {
			return err
		}
	}
	if err := q.AddCorrection(ctx, govsql.AddCorrectionParams{MeetingID: id, ElementID: el.ID, Kind: kind, FromOutcome: *prev.outcome,
		FromNote: prev.note, FromConditions: prev.conditions, Outcome: in.Decision, Note: sqlval.OptionalString(in.Note),
		Conditions: sqlval.OptionalString(in.Conditions), Reason: in.Reason, StepID: newStep, CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return err
	}
	field := "corrected"
	action := "governance.meeting.decision_correct"
	if kind == "rectification" {
		field, action = "rectified", "governance.minutes.rectify"
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "meeting", field, correctionActivity{MeetingID: id, Body: m.Body,
		ScheduledAt: m.ScheduledAt, Decision: in.Decision, From: *prev.outcome, Reason: in.Reason, Conditions: in.Conditions}, nil); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		correctionAudit{ElementID: el.ID, From: *prev.outcome, Decision: in.Decision, Reason: in.Reason, StepReopened: prev.stepID, StepDecided: newStep})
}

// correctionActivity è il fatto che compare nella storia dell'elemento corretto o rettificato.
type correctionActivity struct {
	MeetingID   string    `json:"meeting_id"`
	Body        string    `json:"body"`
	ScheduledAt time.Time `json:"scheduled_at"`
	Decision    string    `json:"decision"`
	From        string    `json:"from"`
	Reason      string    `json:"reason"`
	Conditions  string    `json:"conditions"`
}

// correctionAudit è ciò che il registro conserva della correzione.
type correctionAudit struct {
	ElementID    string  `json:"element_id"`
	From         string  `json:"from"`
	Decision     string  `json:"decision"`
	Reason       string  `json:"reason"`
	StepReopened *string `json:"step_reopened"`
	StepDecided  *string `json:"step_decided"`
}

// meetingMoved e meetingCancelled sono i fatti che le richieste all'ordine del giorno ricevono nella storia.
type meetingMoved struct {
	MeetingID   string    `json:"meeting_id"`
	Body        string    `json:"body"`
	ScheduledAt time.Time `json:"scheduled_at"`
	Before      time.Time `json:"before"`
}

type meetingCancelled struct {
	MeetingID   string    `json:"meeting_id"`
	Body        string    `json:"body"`
	ScheduledAt time.Time `json:"scheduled_at"`
	Reason      string    `json:"reason"`
}

// agendaMoved: la seduta è stata spostata, le richieste all'ordine del giorno lo dicono nella storia.
func (s *Service) agendaMoved(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting, at time.Time) error {
	return s.agendaNote(ctx, tx, actor, m, "moved", meetingMoved{MeetingID: m.ID, Body: m.Body, ScheduledAt: at, Before: m.ScheduledAt})
}

// agendaCancelled: la seduta è stata annullata, con il perché.
func (s *Service) agendaCancelled(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting, reason string) error {
	return s.agendaNote(ctx, tx, actor, m, "cancelled", meetingCancelled{MeetingID: m.ID, Body: m.Body, ScheduledAt: m.ScheduledAt, Reason: reason})
}

func (s *Service) agendaNote(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting, field string, added any) error {
	ids, err := govsql.New(tx).UndecidedItemElements(ctx, m.ID)
	if err != nil {
		return err
	}
	for _, el := range ids {
		if err := engine.AddActivity(ctx, tx, el, actor.MemberID, "meeting", field, added, nil); err != nil {
			return err
		}
	}
	return nil
}
