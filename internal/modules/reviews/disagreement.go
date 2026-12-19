package reviews

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Il disaccordo sull'esito. Chi ha chiesto la valutazione (o chi amministra, d'ufficio) non è d'accordo con l'esito
// e lo dice, con il perché: la valutazione sale al livello sopra chi ha deciso, che conferma l'esito o lo cambia.
// Il livello sopra è il responsabile del team valutatore; se ha deciso lui, o il team non ne ha uno, decide chi
// amministra l'organizzazione. Finché il disaccordo è aperto la valutazione conta come aperta per i cancelli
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

// disputeOpenSQL: la valutazione ha un disaccordo che aspetta la decisione (alias della tabella come argomento).
func disputeOpenSQL(alias string) string {
	return alias + ".dispute_at is not null and " + alias + ".dispute_decided_at is null"
}

// disputeLead: il livello sopra chi ha deciso. Vuoto: decide chi amministra l'organizzazione.
func disputeLead(r *reviewRow) string {
	if r.LeadID == nil || (r.DecidedBy != nil && *r.DecidedBy == *r.LeadID) {
		return ""
	}
	return *r.LeadID
}

// disputeActors: chi decide sul disaccordo, in parole e come persone da avvisare.
func (s *Service) disputeActors(ctx context.Context, tx pgx.Tx, r *reviewRow) (actors, error) {
	lead := disputeLead(r)
	if lead == "" {
		// Sopra il responsabile non c'è un altro livello: decide chi amministra l'organizzazione, che va avvisato.
		rows, err := tx.Query(ctx, `select m.id::text from members m
			where m.status = 'active' and m.member_type = 'standard'
			  and exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
				where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ro.permissions && array['*', 'tenant.admin']
				  and (ra.member_id = m.id or ra.group_id in (select member_groups(m.id))))`)
		if err != nil {
			return actors{}, err
		}
		admins, err := pgx.CollectRows(rows, pgx.RowTo[string])
		return actors{Who: "chi amministra l'organizzazione", Members: admins}, err
	}
	var name string
	if err := tx.QueryRow(ctx, "select display_name from members where id = $1", lead).Scan(&name); err != nil && err != pgx.ErrNoRows {
		return actors{}, err
	}
	return actors{Who: "il responsabile del team " + r.Team + ": " + name, Members: []string{lead}}, nil
}

// decidesDispute: l'attore è il livello sopra (o amministra l'organizzazione).
func decidesDispute(p *perms, r *reviewRow) bool {
	return p.admin || (!(p.independent && p.conflict) && p.member != "" && p.member == disputeLead(r))
}

// disputeOf legge il disaccordo della valutazione (nil se non c'è).
func (s *Service) disputeOf(ctx context.Context, tx pgx.Tx, r *reviewRow) (*Dispute, error) {
	d := &Dispute{}
	var at *time.Time
	var decision *string
	err := tx.QueryRow(ctx, `select x.dispute_at, bm.display_name, x.dispute_note, x.dispute_decided_at, dm.display_name,
		       x.dispute_decision, x.dispute_decision_note, x.dispute_previous_label
		from ext_review x
		left join members bm on bm.tenant_id = x.tenant_id and bm.id = x.dispute_by
		left join members dm on dm.tenant_id = x.tenant_id and dm.id = x.dispute_decided_by
		where x.element_id = $1`, r.ID).
		Scan(&at, &d.By, &d.Note, &d.DecidedAt, &d.DecidedBy, &decision, &d.DecisionNote, &d.PreviousLabel)
	if err != nil {
		return nil, err
	}
	if at == nil {
		return nil, nil
	}
	d.At, d.Open = *at, d.DecidedAt == nil
	if decision != nil {
		d.Decision = *decision
	}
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
	var closed bool
	err := tx.QueryRow(ctx, "select coalesce((select resolved_at is not null from elements where id = $1), false)", r.RequestID).Scan(&closed)
	return closed, err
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
	switch {
	case r.Stage != StageConcluded || r.SupersededBy != nil:
		return nil, engine.InvalidCode("validation.reviews.dispute_not_concluded", "stage", "il disaccordo si apre sull'esito di una valutazione conclusa e in vigore")
	case d != nil && d.Open:
		return nil, engine.InvalidCode("validation.reviews.dispute_open", "review", "il disaccordo è già aperto: aspetta la decisione")
	case d != nil:
		return nil, engine.InvalidCode("validation.reviews.dispute_decided", "review", "sul disaccordo ha già deciso il livello sopra: per rifare la valutazione se ne apre una nuova")
	}
	if ok, err := s.canDispute(ctx, tx, p, r, d); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.InvalidCode("validation.reviews.dispute_subject_closed", "review", "la richiesta o il progetto è chiuso: l'esito non si discute più")
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return nil, engine.Required("note", "scrivi perché non sei d'accordo con l'esito")
	}
	if len(note) > 10000 {
		return nil, engine.InvalidCode("validation.reviews.note_too_long", "note", "motivazione troppo lunga")
	}
	if _, err := tx.Exec(ctx, `update ext_review set dispute_at = now(), dispute_by = $2, dispute_note = $3 where element_id = $1`,
		r.ID, sqlval.Nullable(actor.MemberID), note); err != nil {
		return nil, err
	}
	a, err := s.disputeActors(ctx, tx, r)
	if err != nil {
		return nil, err
	}
	if err := s.disputeActivity(ctx, tx, actor, r, "dispute_opened", map[string]any{"note": note, "who": a.Who, "outcome": sqlval.Deref(r.OutcomeLabel)}); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "review.dispute", EntityType: TypeKey, EntityID: r.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"outcome": sqlval.Deref(r.Outcome), "note": note}}); err != nil {
		return nil, err
	}
	if len(a.Members) > 0 {
		if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindReview, ElementID: r.ID, ActorID: actor.MemberID, Members: a.Members,
			Payload: map[string]any{"event": "dispute", "team": r.Team, "outcome": sqlval.Deref(r.OutcomeLabel)}}); err != nil {
			return nil, err
		}
	}
	return s.View(ctx, tx, actor, el.ID)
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
	var o *Outcome
	for i := range r.Outcomes {
		if r.Outcomes[i].Key == in.Outcome {
			o = &r.Outcomes[i]
		}
	}
	if o == nil {
		return nil, engine.InvalidValue("outcome", "esito non ammesso per questo tipo di valutazione")
	}
	note := strings.TrimSpace(in.Note)
	if note == "" {
		return nil, engine.Required("note", "scrivi il perché della decisione sul disaccordo")
	}
	if len(note) > 10000 {
		return nil, engine.InvalidCode("validation.reviews.note_too_long", "note", "motivazione troppo lunga")
	}
	var proposed, accepted int
	if err := tx.QueryRow(ctx, `select count(*) filter (where status = 'proposed')::int, count(*) filter (where status = 'accepted')::int
		from review_prescriptions where review_id = $1`, r.ID).Scan(&proposed, &accepted); err != nil {
		return nil, err
	}
	switch {
	case proposed > 0:
		return nil, engine.InvalidParams("validation.reviews.prescriptions_pending", "prescriptions", map[string]any{"n": proposed}, "conferma o scarta le %d prescrizioni proposte prima dell'esito", proposed)
	case o.Polarity == "positive" && accepted > 0:
		return nil, engine.InvalidCode("validation.reviews.outcome_with_prescriptions", "outcome", "ci sono prescrizioni accettate: scegli un esito con prescrizioni")
	case o.Polarity == "conditional" && accepted == 0:
		return nil, engine.InvalidParams("validation.reviews.outcome_needs_prescription", "outcome", map[string]any{"label": o.Label}, "«%s» richiede almeno una prescrizione accettata", o.Label)
	}
	lead := disputeLead(r)
	if lead != "" && p.member != lead {
		// Chi amministra decide al posto del responsabile: resta scritto, e il responsabile lo sa.
		a, err := s.disputeActors(ctx, tx, r)
		if err != nil {
			return nil, err
		}
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "review.decide", ElementID: r.ID, InPlaceOf: a.Who,
			Members: a.Members, Reason: note, NeedReason: true, Extra: map[string]any{"review": r.Key, "team": r.Team}}); err != nil {
			return nil, err
		}
	}
	decision, previous := "confirmed", ""
	if r.Outcome == nil || *r.Outcome != o.Key {
		decision, previous = "changed", sqlval.Deref(r.OutcomeLabel)
	}
	if _, err := tx.Exec(ctx, `update ext_review set dispute_decided_at = now(), dispute_decided_by = $2, dispute_decision = $3,
		dispute_decision_note = $4, dispute_previous_label = $5, outcome = $6, outcome_label = $7, outcome_polarity = $8
		where element_id = $1`, r.ID, sqlval.Nullable(actor.MemberID), decision, note, previous, o.Key, o.Label, o.Polarity); err != nil {
		return nil, err
	}
	payload := map[string]any{"decision": decision, "outcome": o.Label, "note": note}
	if previous != "" {
		payload["previous"] = previous
	}
	if err := s.disputeActivity(ctx, tx, actor, r, "dispute_decided", payload); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "review.dispute_decide", EntityType: TypeKey, EntityID: r.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"decision": decision, "outcome": o.Key, "previous": sqlval.Deref(r.Outcome)}}); err != nil {
		return nil, err
	}
	if decision == "changed" {
		// L'esito nuovo arriva sulla richiesta o sul progetto come quello di prima: campi di uscita e regole.
		suggested := ""
		if ev, _, err := s.evaluate(ctx, tx, r); err != nil {
			return nil, err
		} else if slices.ContainsFunc(r.Outcomes, func(x Outcome) bool { return x.Key == ev.Proposed }) {
			suggested = ev.Proposed
		}
		r.Outcome, r.OutcomeLabel, r.OutcomePolarity = &o.Key, &o.Label, &o.Polarity
		if err := s.writeOutputs(ctx, tx, actor, r, o, suggested); err != nil {
			return nil, err
		}
	}
	event := "dispute_confirmed"
	if decision == "changed" {
		event = "dispute_changed"
	}
	if err := s.notifyOwners(ctx, tx, actor, r, event, "outcome", o.Label); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// disputeActivity scrive il passo del disaccordo nella storia della valutazione e in quella della richiesta o del
// progetto (e dell'impatto o del work package).
func (s *Service) disputeActivity(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, event string, extra map[string]any) error {
	if err := s.requestActivity(ctx, tx, actor, r, event, extra); err != nil {
		return err
	}
	payload := map[string]any{"review": r.Key, "type": r.TypeName, "team": r.Team}
	for k, v := range extra {
		payload[k] = v
	}
	return engine.AddActivity(ctx, tx, r.ID, actor.MemberID, "review", event, payload, nil)
}
