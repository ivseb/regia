package governance

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/platform/audit"
)

// Correzioni della seduta (verifica di usabilità, terza ondata).
//
// G10. Una seduta spostata o annullata lo dice nella storia delle richieste all'ordine del giorno.
//
// G11. Una decisione registrata per errore si corregge, sempre con la motivazione:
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
	rows, err := tx.Query(ctx, `select c.element_id::text, c.kind, c.from_outcome, c.from_note, c.from_conditions, c.outcome, c.note, c.conditions,
		c.reason, mb.display_name, c.created_at
		from meeting_decision_corrections c left join members mb on mb.tenant_id = c.tenant_id and mb.id = c.created_by
		where c.meeting_id = $1 order by c.created_at, c.id`, m.ID)
	if err != nil {
		return err
	}
	byElement := map[string][]Correction{}
	var el string
	var c Correction
	if _, err := pgx.ForEachRow(rows, []any{&el, &c.Kind, &c.FromOutcome, &c.FromNote, &c.FromConditions, &c.Outcome, &c.Note, &c.Conditions,
		&c.Reason, &c.By, &c.At}, func() error {
		byElement[el] = append(byElement[el], c)
		return nil
	}); err != nil {
		return err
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
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" {
		return nil, engine.Required("reason", "scrivi perché correggi la decisione: resta nella storia")
	}
	if len([]rune(in.Reason)) > 2000 {
		return nil, engine.TooLong("reason", 2000, "motivazione troppo lunga")
	}
	// Chi amministra l'organizzazione corregge d'ufficio al posto di chi presiede (engine/ufficio.go).
	if m.ByAdmin || (kind == "rectification" && (m.ChairID == nil || *m.ChairID != actor.MemberID)) {
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "meeting.correct", InPlaceOf: m.Officers, Members: m.officers(),
			Reason: in.Reason, NeedReason: true, Extra: map[string]any{"meeting_id": m.ID, "body": m.Body, "kind": kind}}); err != nil {
			return nil, err
		}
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
	var outcome, note, conditions *string
	var stepID *string
	err = tx.QueryRow(ctx, `select outcome, note, conditions, step_id::text from meeting_items where meeting_id = $1 and element_id = $2 for update`,
		id, el.ID).Scan(&outcome, &note, &conditions, &stepID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.InvalidParams("validation.governance.agenda_item_absent", "element", map[string]any{"key": el.Key}, "%s non è all'ordine del giorno", el.Key)
	}
	if err != nil {
		return nil, err
	}
	if outcome == nil {
		return nil, engine.InvalidParams("validation.governance.correct_undecided", "element", map[string]any{"key": el.Key},
			"%s non è ancora stato deciso: registra la decisione", el.Key)
	}
	// Dopo il verbale vale l'ultima rettifica, se c'è.
	for _, it := range m.Items {
		if it.ElementID != el.ID || len(it.Corrections) == 0 || kind != "rectification" {
			continue
		}
		last := it.Corrections[len(it.Corrections)-1]
		outcome, note, conditions = &last.Outcome, last.Note, last.Conditions
		if err := tx.QueryRow(ctx, `select step_id::text from meeting_decision_corrections where meeting_id = $1 and element_id = $2
			order by created_at desc, id desc limit 1`, id, el.ID).Scan(&stepID); err != nil {
			return nil, err
		}
	}
	if *outcome == in.Decision && deref(note) == in.Note && deref(conditions) == in.Conditions && len(in.ConditionItems) == 0 {
		return nil, engine.InvalidCode("validation.governance.correct_same", "decision", "la decisione è la stessa: cambia l'esito, la nota o le condizioni")
	}
	// Il passo deciso per errore torna in attesa (anche la richiesta e la fase, se l'aveva chiusa).
	if stepID != nil {
		if err := s.approvals.ReopenStep(ctx, tx, actor, *stepID, in.Reason); err != nil {
			return nil, err
		}
	}
	// La decisione giusta chiude il passo dell'organo, come una decisione in seduta.
	var newStep *string
	if in.Decision != "informational" {
		err = tx.QueryRow(ctx, `select st.id::text from approval_steps st
			join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.status = 'pending'
			where rq.element_id = $1 and st.approver_body_id = $2 and st.decision = 'pending'
			order by st.ordinal limit 1`, el.ID, m.BodyID).Scan(&newStep)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if newStep != nil {
			if err := s.approvals.Decide(ctx, tx, actor, *newStep, approval.DecideInput{
				Decision: in.Decision, Comment: in.Note, Conditions: in.Conditions, ConditionItems: in.ConditionItems, MeetingID: id,
			}); err != nil {
				return nil, err
			}
		}
	}
	if kind == "correction" {
		if _, err := tx.Exec(ctx, `update meeting_items set outcome = $3, note = $4, conditions = $5, decided_by = $6, decided_at = now(), step_id = $7
			where meeting_id = $1 and element_id = $2`, id, el.ID, in.Decision, nullable(in.Note), nullable(in.Conditions), actor.MemberID, newStep); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `insert into meeting_decision_corrections (tenant_id, meeting_id, element_id, kind, from_outcome, from_note, from_conditions,
		outcome, note, conditions, reason, step_id, created_by) values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		id, el.ID, kind, *outcome, note, conditions, in.Decision, nullable(in.Note), nullable(in.Conditions), in.Reason, newStep,
		nullable(actor.MemberID)); err != nil {
		return nil, err
	}
	field := "corrected"
	action := "governance.meeting.decision_correct"
	if kind == "rectification" {
		field, action = "rectified", "governance.minutes.rectify"
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "meeting", field, map[string]any{"meeting_id": id, "body": m.Body,
		"scheduled_at": m.ScheduledAt, "decision": in.Decision, "from": *outcome, "reason": in.Reason, "conditions": in.Conditions}, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: action, EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"element_id": el.ID, "from": *outcome, "decision": in.Decision, "reason": in.Reason,
			"step_reopened": stepID, "step_decided": newStep}}); err != nil {
		return nil, err
	}
	return s.Meeting(ctx, tx, actor, id)
}

// agendaMoved: la seduta è stata spostata, le richieste all'ordine del giorno lo dicono nella storia.
func (s *Service) agendaMoved(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting, at time.Time) error {
	return s.agendaNote(ctx, tx, actor, m, "moved", map[string]any{"meeting_id": m.ID, "body": m.Body, "scheduled_at": at, "before": m.ScheduledAt})
}

// agendaCancelled: la seduta è stata annullata, con il perché.
func (s *Service) agendaCancelled(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting, reason string) error {
	return s.agendaNote(ctx, tx, actor, m, "cancelled", map[string]any{"meeting_id": m.ID, "body": m.Body, "scheduled_at": m.ScheduledAt, "reason": reason})
}

func (s *Service) agendaNote(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting, field string, added map[string]any) error {
	rows, err := tx.Query(ctx, `select element_id::text from meeting_items where meeting_id = $1 and outcome is null`, m.ID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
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

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
