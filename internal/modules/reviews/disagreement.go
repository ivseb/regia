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
	"regia/internal/platform/sqlval"
)

// Il disaccordo sull'esito. Chi ha chiesto la valutazione (o chi amministra, d'ufficio) non è d'accordo con l'esito
// e lo dice, con il perché: la valutazione sale al livello sopra chi ha deciso, che conferma l'esito o lo cambia.
// Il livello sopra è il responsabile del team valutatore; se ha deciso lui, o il team non ne ha uno, decide chi
// amministra l'organizzazione. Se la valutazione si è chiusa da sola decide il team, che non l'aveva ancora vista. Finché il disaccordo è aperto la valutazione conta come aperta per i cancelli
// (countsSQL, projectFacts, gateItems): la richiesta o il progetto non vanno avanti su un esito contestato.
// Un disaccordo per valutazione: la decisione del livello sopra chiude. La salita a tempo (sla.go) resta com'è.

// Dispute è il disaccordo sull'esito di una valutazione conclusa.
type Dispute struct {
	At   time.Time `json:"at"`
	By   *string   `json:"by"`
	Note string    `json:"note"`
	// Open: aspetta la decisione del livello sopra. Who: chi decide, in parole.
	Open bool   `json:"open"`
	Who  string `json:"who,omitempty"`
	// ByAdmin: chi guarda decide d'ufficio, da amministratore, al posto di Who.
	ByAdmin bool `json:"by_admin,omitempty"`
	// La decisione: l'esito confermato («confirmed») o cambiato («changed», con l'esito di prima).
	Decision      string     `json:"decision,omitempty"`
	DecisionNote  string     `json:"decision_note,omitempty"`
	DecidedAt     *time.Time `json:"decided_at,omitempty"`
	DecidedBy     *string    `json:"decided_by,omitempty"`
	PreviousLabel string     `json:"previous_label,omitempty"`
}

// disputeLead: il livello sopra chi ha deciso. Vuoto: decide chi amministra l'organizzazione.
func disputeLead(r *reviewRow) string {
	if r.LeadID == nil || (r.DecidedBy != nil && *r.DecidedBy == *r.LeadID) {
		return ""
	}
	return *r.LeadID
}

// disputeToTeam: la valutazione si è chiusa da sola e nessuno l'ha guardata: il disaccordo è il primo esame, e lo fa il
// team (chiunque ne faccia parte o lo guidi).
func disputeToTeam(r *reviewRow) bool { return r.AnswersClose == closeDone }

// disputeActors: chi decide sul disaccordo, in parole e come persone da avvisare.
func (s *Service) disputeActors(ctx context.Context, tx pgx.Tx, r *reviewRow) (actors, error) {
	if disputeToTeam(r) {
		if a, err := s.teamActors(ctx, tx, r); err != nil || len(a.Members) > 0 {
			return a, err
		}
	}
	lead := disputeLead(r)
	if lead == "" {
		// Sopra il responsabile non c'è un altro livello: decide chi amministra l'organizzazione, che va avvisato.
		admins, err := reviewsql.New(tx).DisputeAdmins(ctx)
		return actors{Who: "chi amministra l'organizzazione", Members: admins}, err
	}
	name, err := reviewsql.New(tx).MemberDisplayName(ctx, lead)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return actors{}, err
	}
	return actors{Who: "il responsabile del team " + r.Team + ": " + name, Members: []string{lead}}, nil
}

// decidesDispute: l'attore è il livello sopra (o amministra l'organizzazione).
func decidesDispute(p *perms, r *reviewRow) bool { return p.admin || ownDispute(p, r) }

// ownDispute: decide sul disaccordo per il proprio ruolo (senza i poteri d'ufficio).
func ownDispute(p *perms, r *reviewRow) bool {
	if p.member == "" || (p.independent && p.conflict) {
		return false
	}
	return p.member == disputeLead(r) || (disputeToTeam(r) && p.team)
}

// disputeByAdmin: chi amministra decide al posto di chi dovrebbe farlo (e non perché non c'è nessun altro).
func disputeByAdmin(p *perms, r *reviewRow) bool {
	if disputeToTeam(r) {
		return r.UnitID != "" && !p.team && !p.lead
	}
	return disputeLead(r) != "" && p.member != disputeLead(r)
}

// disputeOf legge il disaccordo della valutazione (nil se non c'è).
func (s *Service) disputeOf(ctx context.Context, tx pgx.Tx, r *reviewRow) (*Dispute, error) {
	x, err := reviewsql.New(tx).DisputeOf(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	if x.DisputeAt == nil {
		return nil, nil
	}
	d := &Dispute{By: x.DisputeBy, Note: x.DisputeNote, DecidedAt: x.DisputeDecidedAt, DecidedBy: x.DisputeDecidedBy,
		Decision: sqlval.Deref(x.DisputeDecision), DecisionNote: x.DisputeDecisionNote, PreviousLabel: x.DisputePreviousLabel}
	d.At, d.Open = *x.DisputeAt, d.DecidedAt == nil
	if d.Open {
		a, err := s.disputeActors(ctx, tx, r)
		if err != nil {
			return nil, err
		}
		d.Who = a.Who
	}
	return d, nil
}

// subjectClosed: la richiesta o il progetto della valutazione è chiuso o annullato.
func subjectClosed(ctx context.Context, tx pgx.Tx, r *reviewRow) (bool, error) {
	return reviewsql.New(tx).SubjectClosed(ctx, r.RequestID)
}

// canDispute: chi ha chiesto la valutazione (o chi amministra) apre il disaccordo su una valutazione conclusa,
// in vigore, che non ne ha già avuto uno.
func (s *Service) canDispute(ctx context.Context, tx pgx.Tx, p *perms, r *reviewRow, d *Dispute) (bool, error) {
	if !(p.owner || p.admin) || r.Stage != StageConcluded || r.SupersededBy != nil || d != nil {
		return false, nil
	}
	closed, err := subjectClosed(ctx, tx, r)
	return !closed, err
}

// OpenDispute apre il disaccordo sull'esito, con il perché: la valutazione sale al livello sopra.
func (s *Service) OpenDispute(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, note string) (*View, error) {
	el, r, err := s.resolve(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, err
	}
	p, err := s.permsOf(ctx, tx, actor, r)
	if err != nil {
		return nil, err
	}
	if !(p.owner || p.admin) {
		return nil, engine.ErrForbidden
	}
	d, err := s.disputeOf(ctx, tx, r)
	if err != nil {
		return nil, err
	}
	if err := s.checkDisputable(ctx, tx, p, r, d); err != nil {
		return nil, err
	}
	note, err = disputeNoteOf(note)
	if err != nil {
		return nil, err
	}
	if err := reviewsql.New(tx).OpenDispute(ctx, reviewsql.OpenDisputeParams{ElementID: r.ID, DisputeBy: sqlval.OptionalString(actor.MemberID), DisputeNote: note}); err != nil {
		return nil, err
	}
	if disputeToTeam(r) {
		if err := setUnitRole(ctx, tx, actor, r.ID, RoleTeam, r.UnitID); err != nil {
			return nil, err
		}
	}
	a, err := s.disputeActors(ctx, tx, r)
	if err != nil {
		return nil, err
	}
	if err := s.disputeActivity(ctx, tx, actor, r, "dispute_opened", disputeOpenedEvent{reviewHead: r.head(), Note: note, Who: a.Who, Outcome: sqlval.Deref(r.OutcomeLabel)}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "review.dispute", EntityType: TypeKey, EntityID: r.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		struct {
			Outcome string `json:"outcome"`
			Note    string `json:"note"`
		}{sqlval.Deref(r.Outcome), note}); err != nil {
		return nil, err
	}
	if len(a.Members) > 0 {
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReview, ElementID: r.ID, ActorID: actor.MemberID, Members: a.Members},
			reviewNotice{Event: "dispute", Team: r.Team, Outcome: new(sqlval.Deref(r.OutcomeLabel))}); err != nil {
			return nil, err
		}
	}
	return s.View(ctx, tx, actor, el.ID)
}

// checkDisputable dice perché il disaccordo non si può aprire: esito non in vigore, già aperto o già deciso, richiesta chiusa.
func (s *Service) checkDisputable(ctx context.Context, tx pgx.Tx, p *perms, r *reviewRow, d *Dispute) error {
	switch {
	case r.Stage != StageConcluded || r.SupersededBy != nil:
		return engine.InvalidCode("validation.reviews.dispute_not_concluded", "stage", "il disaccordo si apre sull'esito di una valutazione conclusa e in vigore")
	case d != nil && d.Open:
		return engine.InvalidCode("validation.reviews.dispute_open", "review", "il disaccordo è già aperto: aspetta la decisione")
	case d != nil:
		return engine.InvalidCode("validation.reviews.dispute_decided", "review", "sul disaccordo ha già deciso il livello sopra: per rifare la valutazione se ne apre una nuova")
	}
	if ok, err := s.canDispute(ctx, tx, p, r, d); err != nil {
		return err
	} else if !ok {
		return engine.InvalidCode("validation.reviews.dispute_subject_closed", "review", "la richiesta o il progetto è chiuso: l'esito non si discute più")
	}
	return nil
}

// disputeNoteOf ripulisce la motivazione del disaccordo e ne controlla presenza e lunghezza.
func disputeNoteOf(note string) (string, error) {
	note = strings.TrimSpace(note)
	if note == "" {
		return "", engine.Required("note", "scrivi perché non sei d'accordo con l'esito")
	}
	if len(note) > 10000 {
		return "", engine.InvalidCode("validation.reviews.note_too_long", "note", "motivazione troppo lunga")
	}
	return note, nil
}

// DecideDispute è la decisione del livello sopra: conferma l'esito (lo stesso) o lo cambia, sempre con il perché.
// Valgono le regole dell'esito: uno favorevole non ha prescrizioni accettate, uno «con prescrizioni» ne ha almeno
// una; finché il disaccordo è aperto chi decide rivede anche le prescrizioni (teamInExam).
func (s *Service) DecideDispute(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in DecisionInput) (*View, error) {
	el, r, err := s.resolve(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, err
	}
	p, err := s.permsOf(ctx, tx, actor, r)
	if err != nil {
		return nil, err
	}
	if !decidesDispute(p, r) {
		return nil, engine.ErrForbidden
	}
	d, err := s.disputeOf(ctx, tx, r)
	if err != nil {
		return nil, err
	}
	if d == nil || !d.Open {
		return nil, engine.InvalidCode("validation.reviews.dispute_none", "review", "non c'è un disaccordo da decidere su questa valutazione")
	}
	o, note, err := disputeDecision(r, in)
	if err != nil {
		return nil, err
	}
	if err := s.checkDisputePrescriptions(ctx, tx, r, o); err != nil {
		return nil, err
	}
	if err := s.recordDisputeByAdmin(ctx, tx, actor, p, r, note); err != nil {
		return nil, err
	}
	decision, previous := "confirmed", ""
	if r.Outcome == nil || *r.Outcome != o.Key {
		decision, previous = "changed", sqlval.Deref(r.OutcomeLabel)
	}
	if err := reviewsql.New(tx).DecideDispute(ctx, reviewsql.DecideDisputeParams{ElementID: r.ID, DecidedBy: sqlval.OptionalString(actor.MemberID),
		Decision: decision, DecisionNote: note, PreviousLabel: previous, Outcome: o.Key, OutcomeLabel: o.Label, OutcomePolarity: o.Polarity}); err != nil {
		return nil, err
	}
	if err := s.disputeActivity(ctx, tx, actor, r, "dispute_decided",
		disputeDecidedEvent{reviewHead: r.head(), Decision: decision, Outcome: o.Label, Note: note, Previous: previous}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "review.dispute_decide", EntityType: TypeKey, EntityID: r.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		struct {
			Decision string `json:"decision"`
			Outcome  string `json:"outcome"`
			Previous string `json:"previous"`
		}{decision, o.Key, sqlval.Deref(r.Outcome)}); err != nil {
		return nil, err
	}
	if decision == "changed" {
		if err := s.applyChangedOutcome(ctx, tx, actor, r, o); err != nil {
			return nil, err
		}
	}
	event := "dispute_confirmed"
	if decision == "changed" {
		event = "dispute_changed"
	}
	if err := s.notifyOwners(ctx, tx, actor, r, event, o.Label); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// disputeDecision sceglie l'esito deciso tra quelli del tipo e controlla la nota della decisione.
func disputeDecision(r *reviewRow, in DecisionInput) (*Outcome, string, error) {
	var o *Outcome
	for i := range r.Outcomes {
		if r.Outcomes[i].Key == in.Outcome {
			o = &r.Outcomes[i]
		}
	}
	if o == nil {
		return nil, "", engine.InvalidValue("outcome", "esito non ammesso per questo tipo di valutazione")
	}
	note := strings.TrimSpace(in.Note)
	if note == "" {
		return nil, "", engine.Required("note", "scrivi il perché della decisione sul disaccordo")
	}
	if len(note) > 10000 {
		return nil, "", engine.InvalidCode("validation.reviews.note_too_long", "note", "motivazione troppo lunga")
	}
	return o, note, nil
}

// checkDisputePrescriptions applica all'esito deciso le regole sulle prescrizioni: nessuna da confermare, nessuna accettata per un esito favorevole, almeno una per «con prescrizioni».
func (s *Service) checkDisputePrescriptions(ctx context.Context, tx pgx.Tx, r *reviewRow, o *Outcome) error {
	counts, err := reviewsql.New(tx).PrescriptionCounts(ctx, r.ID)
	if err != nil {
		return err
	}
	proposed, accepted := int(counts.Proposed), int(counts.Accepted)
	switch {
	case proposed > 0:
		return engine.InvalidParams("validation.reviews.prescriptions_pending", "prescriptions", map[string]any{"n": proposed}, "conferma o scarta le %d prescrizioni proposte prima dell'esito", proposed)
	case o.Polarity == "positive" && accepted > 0:
		return engine.InvalidCode("validation.reviews.outcome_with_prescriptions", "outcome", "ci sono prescrizioni accettate: scegli un esito con prescrizioni")
	case o.Polarity == "conditional" && accepted == 0:
		return engine.InvalidParams("validation.reviews.outcome_needs_prescription", "outcome", map[string]any{"label": o.Label}, "«%s» richiede almeno una prescrizione accettata", o.Label)
	}
	return nil
}

// recordDisputeByAdmin lascia scritto che chi amministra decide al posto del responsabile (e lo fa sapere a lui).
func (s *Service) recordDisputeByAdmin(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *perms, r *reviewRow, note string) error {
	if disputeByAdmin(p, r) {
		// Chi amministra decide al posto del responsabile (o del team): resta scritto, e chi doveva deciderlo lo sa.
		a, err := s.disputeActors(ctx, tx, r)
		if err != nil {
			return err
		}
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "review.decide", ElementID: r.ID, InPlaceOf: a.Who,
			Members: a.Members, Reason: note, NeedReason: true, Extra: map[string]any{"review": r.Key, "team": r.Team}}); err != nil {
			return err
		}
	}
	return nil
}

// applyChangedOutcome porta l'esito cambiato sulla richiesta o sul progetto come quello di prima: campi di uscita e regole.
func (s *Service) applyChangedOutcome(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, o *Outcome) error {
	suggested := ""
	if ev, _, err := s.evaluate(ctx, tx, r); err != nil {
		return err
	} else if slices.ContainsFunc(r.Outcomes, func(x Outcome) bool { return x.Key == ev.Proposed }) {
		suggested = ev.Proposed
	}
	r.Outcome, r.OutcomeLabel, r.OutcomePolarity = &o.Key, &o.Label, &o.Polarity
	if err := s.writeOutputs(ctx, tx, actor, r, o, suggested); err != nil {
		return err
	}
	return nil
}

// disputeActivity scrive il passo del disaccordo nella storia della valutazione e in quella della richiesta o del
// progetto (e dell'impatto o del work package).
func (s *Service) disputeActivity(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, event string, payload any) error {
	if err := s.requestActivity(ctx, tx, actor, r, event, payload); err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, r.ID, actor.MemberID, "review", event, payload, nil)
}
