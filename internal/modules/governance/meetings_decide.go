package governance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

// DecisionInput è la decisione dell'organo su un punto.
type DecisionInput struct {
	Decision   string `json:"decision"` // approved | approved_with_conditions | rejected | deferred | informational
	Note       string `json:"note"`
	Conditions string `json:"conditions"`
	// ConflictConfirmed: chi registra ha confermato dopo l'avviso di conflitto d'interesse: resta nell'audit.
	ConflictConfirmed bool `json:"conflict_confirmed"`
	// ConditionItems: le condizioni una per una, con responsabile e scadenza. Senza, ogni riga
	// di Conditions diventa una voce.
	ConditionItems []approval.ConditionInput `json:"condition_items"`
}

// officers sono il presidente e il segretario, da avvisare quando chi amministra agisce al loro posto.
func (m *Meeting) officers() []string {
	var out []string
	for _, p := range []*string{m.ChairID, m.SecretaryID} {
		if p != nil {
			out = append(out, *p)
		}
	}
	return out
}

// Decide registra la decisione su un punto dell'ordine del giorno. Se la richiesta ha un
// passo di approvazione attivo assegnato all'organo, la decisione lo chiude con
// approval.Service.Decide (attore: il presidente o il segretario), così la richiesta
// avanza da sola secondo la politica. Serve il quorum, salvo per la presa d'atto.
func (s *Service) Decide(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, ref string, in DecisionInput) (*Meeting, error) {
	m, err := s.head(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if !m.CanDecide {
		return nil, engine.ErrForbidden
	}
	if m.Status != Held {
		return nil, engine.InvalidParams("validation.governance.decisions_after", "status", map[string]any{"status": StatusNames[m.Status]}, "le decisioni si registrano a seduta svolta (ora è %s)", StatusNames[m.Status])
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	if err := s.fill(ctx, tx, m); err != nil {
		return nil, err
	}
	if in.Decision != "informational" && !m.Quorum.Reached {
		return nil, engine.InvalidParams("validation.governance.quorum_missing", "quorum", map[string]any{"present": m.Quorum.Present, "required": m.Quorum.Required}, "quorum non raggiunto: presenti %d votanti su %d richiesti", m.Quorum.Present, m.Quorum.Required)
	}
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	ctx, err = s.recordDecisionByAdmin(ctx, tx, actor, m, el, id, in)
	if err != nil {
		return nil, err
	}
	q := govsql.New(tx)
	item, err := q.LockItem(ctx, govsql.LockItemParams{MeetingID: id, ElementID: el.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.InvalidParams("validation.governance.agenda_item_absent", "element", map[string]any{"key": el.Key}, "%s non è all'ordine del giorno", el.Key)
	}
	if err != nil {
		return nil, err
	}
	decided, purpose := item.Decided, item.Purpose
	if decided {
		return nil, approval.ErrNotPending
	}
	// Un punto con uno scopo diverso dalla decisione ammette solo certi esiti.
	if err := checkOutcome(purpose, in.Decision); err != nil {
		return nil, err
	}
	stepID, err := s.decideBodyStep(ctx, tx, q, actor, m, el, id, purpose, in)
	if err != nil {
		return nil, err
	}
	if err := q.SetItemDecision(ctx, govsql.SetItemDecisionParams{MeetingID: id, ElementID: el.ID, Outcome: &in.Decision, Note: sqlval.OptionalString(in.Note),
		Conditions: sqlval.OptionalString(in.Conditions), DecidedBy: actor.MemberID, StepID: stepID}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "meeting", "decision", decisionFact{MeetingID: id, Body: m.Body, ScheduledAt: m.ScheduledAt,
		Decision: in.Decision, Note: in.Note, Conditions: in.Conditions, Purpose: purpose}, nil); err != nil {
		return nil, err
	}
	if err := s.afterDecision(ctx, tx, actor, ItemDecision{MeetingID: id, BodyID: m.BodyID, BodyKind: m.BodyKind, ElementID: el.ID, Purpose: purpose,
		Outcome: in.Decision, Note: in.Note}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.meeting.decision", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		decisionAudit{ElementID: el.ID, Decision: in.Decision, StepID: stepID, Present: m.Quorum.Present, Required: m.Quorum.Required,
			Conflicts: conflictsOf(m, el.ID), ConflictConfirmed: in.ConflictConfirmed}); err != nil {
		return nil, err
	}
	return s.Meeting(ctx, tx, actor, id)
}

// recordDecisionByAdmin registra l'atto d'ufficio: la motivazione (la nota o quella della richiesta) vale anche per il passo dell'organo.
func (s *Service) recordDecisionByAdmin(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting, el *engine.Element, id string, in DecisionInput) (context.Context, error) {
	if !m.ByAdmin {
		return ctx, nil
	}
	reason := strings.TrimSpace(in.Note)
	if reason == "" {
		reason = engine.ByAdminReasonOf(ctx)
	}
	if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "meeting.decide", ElementID: el.ID, InPlaceOf: m.Officers,
		Members: m.officers(), Reason: reason, NeedReason: true, Extra: map[string]any{"meeting_id": id, "body": m.Body, "decision": in.Decision}}); err != nil {
		return ctx, err
	}
	return engine.WithByAdminReason(ctx, reason), nil
}

// decideBodyStep chiude il passo dell'organo sulla richiesta (il primo ancora da decidere), solo per i punti di decisione.
// Restituisce il passo da collegare al punto: nessuno per la presa d'atto.
func (s *Service) decideBodyStep(ctx context.Context, tx pgx.Tx, q *govsql.Queries, actor engine.Actor, m *Meeting, el *engine.Element, id, purpose string, in DecisionInput) (*string, error) {
	var stepID *string
	if purpose == PurposeDecision {
		step, err := q.OpenBodyStep(ctx, govsql.OpenBodyStepParams{ElementID: &el.ID, BodyID: &m.BodyID})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if err == nil {
			stepID = &step
		}
	}
	if stepID != nil && in.Decision != "informational" {
		if err := s.approvals.Decide(ctx, tx, actor, *stepID, approval.DecideInput{
			Decision: in.Decision, Comment: in.Note, Conditions: in.Conditions, ConditionItems: in.ConditionItems, MeetingID: id,
		}); err != nil {
			return nil, err
		}
	}
	if in.Decision == "informational" {
		stepID = nil
	}
	return stepID, nil
}

// SaveMinutes salva la bozza del verbale (a seduta svolta, prima dell'approvazione). basedAt è il momento della bozza
// generata da cui parte il testo (MinutesDraftAt); nil se si ritocca un testo già salvato.
func (s *Service) SaveMinutes(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, text string, basedAt *time.Time) (*Meeting, error) {
	m, err := s.head(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if !m.CanDecide {
		return nil, engine.ErrForbidden
	}
	if m.Status == Minuted {
		return nil, engine.InvalidCode("validation.governance.minutes_approved_locked", "status", "il verbale è approvato e non si può modificare")
	}
	if m.Status != Held {
		return nil, engine.InvalidCode("validation.governance.minutes_after_meeting", "status", "il verbale si scrive a seduta svolta")
	}
	text = strings.TrimSpace(text)
	if len(text) > 100_000 {
		return nil, engine.InvalidCode("validation.governance.text_too_long", "text", "verbale troppo lungo")
	}
	if err := govsql.New(tx).SaveMinutesText(ctx, govsql.SaveMinutesTextParams{ID: id, Text: sqlval.OptionalString(text), BasedAt: basedAt}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.minutes.draft", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Length int `json:"length"`
	}{len(text)}); err != nil {
		return nil, err
	}
	return s.Meeting(ctx, tx, actor, id)
}

// ApproveMinutes approva il verbale (il presidente): la seduta diventa verbalizzata e da
// quel momento seduta, punti, presenze e verbale sono immutabili, anche nel database.
// L'impronta SHA-256 del testo va nell'audit.
func (s *Service) ApproveMinutes(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Meeting, error) {
	m, err := s.head(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if !m.CanApprove {
		return nil, engine.ErrForbidden
	}
	if m.Status == Minuted {
		return nil, engine.InvalidCode("validation.governance.minutes_already_approved", "status", "il verbale è già approvato")
	}
	if m.Status != Held {
		return nil, engine.InvalidCode("validation.governance.minutes_approve_after", "status", "il verbale si approva a seduta svolta")
	}
	if m.ChairID == nil || *m.ChairID != actor.MemberID {
		var chair []string
		if m.ChairID != nil {
			chair = []string{*m.ChairID}
		}
		who := "chi presiede l'organo"
		if m.Chair != nil {
			who = "presidente " + *m.Chair
		}
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "meeting.approve_minutes", InPlaceOf: who, Members: chair,
			NeedReason: true, Extra: map[string]any{"meeting_id": id, "body": m.Body}}); err != nil {
			return nil, err
		}
	}
	if err := s.fill(ctx, tx, m); err != nil {
		return nil, err
	}
	text := m.MinutesDraft
	if m.Minutes != nil && strings.TrimSpace(*m.Minutes) != "" {
		text = *m.Minutes
	}
	sum := sha256.Sum256([]byte(text))
	hash := hex.EncodeToString(sum[:])
	if err := govsql.New(tx).ApproveMinutesText(ctx, govsql.ApproveMinutesTextParams{ID: id, Text: text, Hash: hash, ApprovedBy: actor.MemberID}); err != nil {
		return nil, err
	}
	for _, it := range m.Items {
		if it.Outcome == nil {
			continue
		}
		if err := engine.AddActivity(ctx, tx, it.ElementID, actor.MemberID, "meeting", "minutes",
			meetingFact{MeetingID: id, Body: m.Body, ScheduledAt: m.ScheduledAt}, nil); err != nil {
			return nil, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.minutes.approve", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		struct {
			SHA256        string `json:"sha256"`
			Items         int    `json:"items"`
			Present       int    `json:"present"`
			QuorumReached bool   `json:"quorum_reached"`
		}{hash, len(m.Items), m.Quorum.Present, m.Quorum.Reached}); err != nil {
		return nil, err
	}
	return s.Meeting(ctx, tx, actor, id)
}
