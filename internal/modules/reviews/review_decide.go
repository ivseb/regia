package reviews

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Prescrizioni ed esito

// Prescription è una prescrizione della valutazione.
type Prescription struct {
	ID        string    `json:"id"`
	Source    string    `json:"source"` // rule | manual
	RuleKey   *string   `json:"rule_key"`
	Text      string    `json:"text"`
	Category  string    `json:"category"`
	Status    string    `json:"status"` // proposed | accepted | rejected
	CreatedBy *string   `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	DecidedBy *string   `json:"decided_by"`
}

func prescriptions(ctx context.Context, tx pgx.Tx, reviewID string) ([]Prescription, error) {
	rows, err := reviewsql.New(tx).Prescriptions(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	return convertRows(rows, func(r reviewsql.PrescriptionsRow) Prescription { return Prescription(r) }), nil
}

// RequirementProposal è un requisito proposto da una regola del questionario. Finché la
// valutazione non si chiude Requirement è vuoto; dopo porta la chiave del requisito creato.
type RequirementProposal struct {
	RuleKey     string  `json:"rule_key"`
	Title       string  `json:"title"`
	Text        string  `json:"text"`
	Category    string  `json:"category"`
	Method      string  `json:"method"`
	Check       *string `json:"check"`
	Requirement *string `json:"requirement"`
}

func requirementProposals(ctx context.Context, tx pgx.Tx, reviewID string) ([]RequirementProposal, error) {
	rows, err := reviewsql.New(tx).RequirementProposals(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	return convertRows(rows, func(r reviewsql.RequirementProposalsRow) RequirementProposal { return RequirementProposal(r) }), nil
}

// PrescriptionInput aggiunge o modifica una prescrizione.
type PrescriptionInput struct {
	Text     *string `json:"text"`
	Category *string `json:"category"`
	Status   *string `json:"status"`
}

func (s *Service) teamInExam(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, *reviewRow, error) {
	el, r, err := s.resolve(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, nil, err
	}
	p, err := s.permsOf(ctx, tx, actor, r)
	if err != nil {
		return nil, nil, err
	}
	if !p.canDecide(r) && !p.team {
		return nil, nil, engine.ErrForbidden
	}
	if r.Stage != StageExam {
		// Con un disaccordo aperto il livello sopra, per decidere, rivede anche le prescrizioni (disagreement.go).
		d, err := s.disputeOf(ctx, tx, r)
		if err != nil {
			return nil, nil, err
		}
		if r.Stage == StageConcluded && d != nil && d.Open && decidesDispute(p, r) {
			return el, r, nil
		}
		return nil, nil, engine.InvalidCode("validation.reviews.prescriptions_in_review", "stage", "le prescrizioni e l'esito si decidono durante l'esame del team")
	}
	if !p.ownDecide(r) && !p.team {
		if err := s.recordByAdmin(ctx, tx, actor, r, "review.prescription", true, "", false); err != nil {
			return nil, nil, err
		}
	}
	return el, r, nil
}

// AddPrescription aggiunge a mano una prescrizione (il team, durante l'esame).
func (s *Service) AddPrescription(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in PrescriptionInput) (*View, error) {
	el, r, err := s.teamInExam(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(sqlval.Deref(in.Text))
	if text == "" || len(text) > 10000 {
		return nil, engine.TooLong("text", 10000, "testo della prescrizione obbligatorio (massimo 10000 caratteri)")
	}
	if err := reviewsql.New(tx).InsertManualPrescription(ctx, reviewsql.InsertManualPrescriptionParams{ID: db.NewID(), ReviewID: r.ID, Text: text,
		Category: strings.TrimSpace(sqlval.Deref(in.Category)), MemberID: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, r.ID, actor.MemberID, "prescription", "added", struct {
		Text string `json:"text"`
	}{text}, nil); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// UpdatePrescription conferma o scarta una proposta, o corregge il testo (il team).
func (s *Service) UpdatePrescription(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, id string, in PrescriptionInput) (*View, error) {
	el, r, err := s.teamInExam(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if in.Status != nil && !slices.Contains([]string{"proposed", "accepted", "rejected"}, *in.Status) {
		return nil, engine.InvalidValue("status", "stato non ammesso (proposed, accepted, rejected)")
	}
	if in.Text != nil {
		if t := strings.TrimSpace(*in.Text); t == "" || len(t) > 10000 {
			return nil, engine.TooLong("text", 10000, "testo della prescrizione obbligatorio (massimo 10000 caratteri)")
		}
	}
	n, err := reviewsql.New(tx).UpdatePrescription(ctx, reviewsql.UpdatePrescriptionParams{ID: id, ReviewID: r.ID, Text: in.Text, Category: in.Category,
		Status: in.Status, DecidedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, engine.ErrNotFound
	}
	if err := engine.AddActivity(ctx, tx, r.ID, actor.MemberID, "prescription", "updated", struct {
		ID     string  `json:"id"`
		Status *string `json:"status"`
	}{id, in.Status}, nil); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// RemovePrescription toglie una prescrizione aggiunta a mano.
func (s *Service) RemovePrescription(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, id string) (*View, error) {
	el, r, err := s.teamInExam(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	n, err := reviewsql.New(tx).DeleteManualPrescription(ctx, reviewsql.DeleteManualPrescriptionParams{ID: id, ReviewID: r.ID})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, engine.InvalidCode("validation.reviews.prescription_manual_only", "id", "si tolgono solo le prescrizioni aggiunte a mano: quelle proposte si scartano")
	}
	return s.View(ctx, tx, actor, el.ID)
}

// DecisionInput è l'esito della valutazione.
type DecisionInput struct {
	Outcome string `json:"outcome"`
	Note    string `json:"note"`
	// Reason: perché chi amministra decide d'ufficio al posto del team (obbligatoria in quel caso; se
	// manca vale la nota dell'esito).
	Reason string `json:"reason,omitempty"`
}

// Decide registra l'esito: solo il team (o il responsabile, se il tipo lo prevede),
// durante l'esame. Le proposte devono essere confermate o scartate; un esito
// favorevole non ha prescrizioni accettate, uno "con prescrizioni" ne ha almeno una.
// La valutazione passa alla fase conclusiva del suo processo.
func (s *Service) Decide(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in DecisionInput) (*View, error) {
	el, r, err := s.resolve(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, err
	}
	p, err := s.permsOf(ctx, tx, actor, r)
	if err != nil {
		return nil, err
	}
	if !p.canDecide(r) {
		return nil, engine.ErrForbidden
	}
	if r.Stage != StageExam {
		return nil, engine.InvalidCode("validation.reviews.outcome_in_review", "stage", "l'esito si decide durante l'esame del team")
	}
	o, accepted, suggested, err := s.checkDecision(ctx, tx, r, in)
	if err != nil {
		return nil, err
	}
	overridden := suggested != "" && suggested != o.Key
	if !p.ownDecide(r) {
		reason := strings.TrimSpace(in.Reason)
		if reason == "" {
			reason = strings.TrimSpace(in.Note)
		}
		if err := s.recordByAdmin(ctx, tx, actor, r, "review.decide", true, reason, true); err != nil {
			return nil, err
		}
	}
	if err := reviewsql.New(tx).ConcludeReview(ctx, reviewsql.ConcludeReviewParams{ElementID: r.ID, Outcome: &o.Key, OutcomeLabel: &o.Label,
		OutcomePolarity: &o.Polarity, DecisionNote: strings.TrimSpace(in.Note), DecidedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := s.moveToFinalPhase(ctx, tx, actor, el, r, in.Note); err != nil {
		return nil, err
	}
	payload := decideAudit{Outcome: o.Key, Prescriptions: accepted, ByAdmin: !p.ownDecide(r), Proposed: suggested}
	if suggested != "" {
		payload.Overridden = &overridden
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "review.decide", EntityType: TypeKey, EntityID: r.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
		return nil, err
	}
	if err := s.requestActivity(ctx, tx, actor, r, "decided", decidedEvent{reviewHead: r.head(), Outcome: o.Label, Polarity: o.Polarity, Prescriptions: accepted}); err != nil {
		return nil, err
	}
	// Il dato dell'elemento: i campi di uscita e le regole «review:<tipo>» (exits.go).
	if err := s.writeOutputs(ctx, tx, actor, r, o, suggested); err != nil {
		return nil, err
	}
	if err := s.notifyOwners(ctx, tx, actor, r, "decided", o.Label); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// checkDecision sceglie l'esito tra quelli del tipo e controlla prescrizioni, motivazioni e l'eventuale esito proposto dal punteggio; restituisce l'esito, le prescrizioni accettate e l'esito proposto.
func (s *Service) checkDecision(ctx context.Context, tx pgx.Tx, r *reviewRow, in DecisionInput) (*Outcome, int, string, error) {
	var o *Outcome
	for i := range r.Outcomes {
		if r.Outcomes[i].Key == in.Outcome {
			o = &r.Outcomes[i]
		}
	}
	if o == nil {
		return nil, 0, "", engine.InvalidValue("outcome", "esito non ammesso per questo tipo di valutazione")
	}
	counts, err := reviewsql.New(tx).PrescriptionCounts(ctx, r.ID)
	if err != nil {
		return nil, 0, "", err
	}
	proposed, accepted := int(counts.Proposed), int(counts.Accepted)
	switch {
	case proposed > 0:
		return nil, 0, "", engine.InvalidParams("validation.reviews.prescriptions_pending", "prescriptions", map[string]any{"n": proposed}, "conferma o scarta le %d prescrizioni proposte prima dell'esito", proposed)
	case o.Polarity == "positive" && accepted > 0:
		return nil, 0, "", engine.InvalidCode("validation.reviews.outcome_with_prescriptions", "outcome", "ci sono prescrizioni accettate: scegli un esito con prescrizioni")
	case o.Polarity == "conditional" && accepted == 0:
		return nil, 0, "", engine.InvalidParams("validation.reviews.outcome_needs_prescription", "outcome", map[string]any{"label": o.Label}, "«%s» richiede almeno una prescrizione accettata", o.Label)
	case o.Polarity == "negative" && strings.TrimSpace(in.Note) == "":
		return nil, 0, "", engine.Required("note", "per un esito non favorevole serve la motivazione")
	}
	ev, def, err := s.evaluate(ctx, tx, r)
	if err != nil {
		return nil, 0, "", err
	}
	if left := def.missingOf(ev, true); len(left) > 0 {
		return nil, 0, "", engine.InvalidParam("validation.reviews.team_answers_missing", "answers", "question", left[0].Label, "prima dell'esito rispondi alle domande che spettano a chi valuta: «%s»", left[0].Label)
	}
	// Il questionario a punteggio propone un esito: sceglierne un altro è lecito, ma serve dire perché.
	suggested := ""
	if ev.Proposed != "" && slices.ContainsFunc(r.Outcomes, func(x Outcome) bool { return x.Key == ev.Proposed }) {
		suggested = ev.Proposed
	}
	if suggested != "" && suggested != o.Key && strings.TrimSpace(in.Note) == "" {
		return nil, 0, "", engine.InvalidCode("validation.reviews.outcome_override_reason", "note", "il questionario proponeva un altro esito: scrivi perché lo cambi")
	}
	if len(in.Note) > 10000 {
		return nil, 0, "", engine.InvalidCode("validation.reviews.note_too_long", "note", "motivazione troppo lunga")
	}
	return o, accepted, suggested, nil
}

// moveToFinalPhase porta il processo della valutazione alla fase conclusiva con un passaggio di sistema.
func (s *Service) moveToFinalPhase(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, r *reviewRow, note string) error {
	// Fase conclusiva del processo della valutazione (passaggio di sistema).
	phases, _, err := s.eng.Phases(ctx, tx, el)
	if err != nil {
		return err
	}
	moved := false
	for _, ph := range phases {
		if ph.Category != "done" || ph.OffPath {
			continue
		}
		if _, err := s.eng.Transition(ctx, tx, actor, el.ID, ph.Name, note, engine.TransitionOpts{System: true}); err != nil {
			var ve *engine.ValidationError
			if errors.As(err, &ve) {
				continue
			}
			return err
		}
		moved = true
		break
	}
	if !moved {
		return engine.InvalidParams("validation.reviews.process_no_final_transition", "process", map[string]any{"state": r.ElementState}, "il processo della valutazione non ha un passaggio di sistema verso una fase conclusiva da %q", r.ElementState)
	}
	return nil
}

// requestActivity scrive nella storia della richiesta (e dell'impatto) un evento della valutazione.
// Il contenuto è quello dell'evento (decidedEvent, disputeOpenedEvent…), che porta già reviewHead.
func (s *Service) requestActivity(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, event string, payload any) error {
	for _, id := range []string{r.RequestID, sqlval.Deref(r.ImpactID)} {
		if id == "" {
			continue
		}
		if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "review", event, payload, nil); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) notifyTeam(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, event string) error {
	members, err := unitMembers(ctx, tx, r.UnitID)
	if err != nil {
		return err
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReview, ElementID: r.ID, ActorID: actor.MemberID,
		Members: append(members, sqlval.Deref(r.LeadID))}, reviewNotice{Event: event, Team: r.Team})
	return err
}

// notifyOwners avvisa chi compila: i titolari del ruolo di owner e i compilatori. Con outcome l'avviso
// riporta anche l'esito.
func (s *Service) notifyOwners(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, event string, outcome ...string) error {
	rows, err := reviewsql.New(tx).OwnerAndCompilerHolders(ctx, reviewsql.OwnerAndCompilerHoldersParams{ElementID: r.ID, Roles: []string{RoleOwner, RoleCompiler}})
	if err != nil {
		return err
	}
	var members, groups []string
	for _, h := range rows {
		members, groups = append(members, sqlval.Deref(h.MemberID)), append(groups, sqlval.Deref(h.GroupID))
	}
	payload := reviewNotice{Event: event, Team: r.Team}
	if len(outcome) > 0 {
		payload.Outcome = &outcome[0]
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReview, ElementID: r.ID, ActorID: actor.MemberID,
		Members: members, Groups: groups}, payload)
	return err
}
