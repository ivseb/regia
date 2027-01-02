package reviews

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/audit"
)

// La valutazione che si chiude da sola. Un tipo può non avere nessuno che decide (DecidersAnswers): quando chi compila
// invia il questionario vale l'esito calcolato dalle risposte, e la valutazione arriva alla fase conclusiva nello
// stesso momento, con gli stessi effetti di una decisione del team (Decide). Se l'esito non si può calcolare, o non va
// d'accordo con le prescrizioni, la valutazione non si ferma: la esamina il team come le altre, e la pagina dice perché.

// Chi decide l'esito di un tipo di valutazione.
const (
	DecidersTeam = "team"
	// DecidersLead: solo il responsabile del team.
	DecidersLead = "lead"
	// DecidersAnswers: nessuno, vale l'esito calcolato dalle risposte.
	DecidersAnswers = "answers"
)

// Com'è andata la chiusura dalle risposte (ext_review.answers_close).
const (
	closePending = "pending" // appena inviata: la chiude la reazione al passaggio, nella stessa transazione
	closeDone    = "closed"
	// Perché la esamina lo stesso il team.
	closeMissing      = "missing"       // mancano risposte obbligatorie o che danno punti
	closeNoScore      = "no_score"      // il modello non calcola esiti
	closeNoOutcome    = "no_outcome"    // con queste risposte il modello non propone un esito di questo tipo
	closeDirectives   = "directives"    // ci sono prescrizioni, e non c'è un solo esito «con prescrizioni» da scegliere
	closeNoDirectives = "no_directives" // l'esito è «con prescrizioni», ma dalle risposte non ne esce nessuna
	closeBlocked      = "blocked"       // il processo della valutazione o i campi da scrivere lo rifiutano
)

// closedByAnswersNote accompagna i passaggi di fase che nessuno ha fatto.
const closedByAnswersNote = "Chiusa dalle risposte: nessuno la esamina."

// answersPlan è ciò che succede inviando la valutazione: l'esito con cui si chiude, oppure perché va al team.
type answersPlan struct {
	Outcome  *Outcome
	Proposed string // l'esito calcolato dal punteggio, che con le prescrizioni può non essere quello finale
	Percent  float64
	Why      string
}

// planAnswersClose sceglie l'esito con cui la valutazione si chiude da sola. Le prescrizioni proposte dalle regole
// contano come accettate: un esito favorevole diventa quello «con prescrizioni», se il tipo ne ha uno solo.
func planAnswersClose(def *Definition, ev *Evaluation, outcomes []Outcome, directives int) answersPlan {
	p := answersPlan{Proposed: ev.Proposed, Percent: ev.Percent}
	byKey := func(o Outcome) bool { return o.Key == ev.Proposed }
	switch {
	case def.Scoring == nil || len(def.Scoring.Thresholds) == 0 || !ev.Scored:
		p.Why = closeNoScore
		return p
	case len(ev.Missing) > 0 || ev.Unscored > 0:
		p.Why = closeMissing
		return p
	case !slices.ContainsFunc(outcomes, byKey):
		p.Why = closeNoOutcome
		return p
	}
	o := outcomes[slices.IndexFunc(outcomes, byKey)]
	if o.Polarity == "positive" && directives > 0 {
		with := conditionalOutcomes(outcomes)
		if len(with) != 1 {
			p.Why = closeDirectives
			return p
		}
		o = with[0]
	}
	if o.Polarity == "conditional" && directives == 0 {
		p.Why = closeNoDirectives
		return p
	}
	p.Outcome = &o
	return p
}

func conditionalOutcomes(outcomes []Outcome) []Outcome {
	return slices.DeleteFunc(slices.Clone(outcomes), func(o Outcome) bool { return o.Polarity != "conditional" })
}

// closesByAnswers: inviando questa valutazione nessuno deve deciderla. Vale al primo invio: una valutazione già passata
// dal team resta al team, anche se torna da compilare.
func closesByAnswers(r *reviewRow) bool {
	return r.Deciders == DecidersAnswers && r.Stage == StageCompile && r.SubmittedAt == nil
}

// teamWaits: il team di una valutazione che si chiude da sola resta fuori, senza ruolo e senza avvisi, finché non gli
// tocca davvero (handToTeam, OpenDispute). Ci entra da subito solo se deve compilarne una parte.
func teamWaits(ctx context.Context, tx pgx.Tx, deciders, templateID string) (bool, error) {
	if deciders != DecidersAnswers {
		return false, nil
	}
	def, _, err := loadTemplateVersion(ctx, tx, templateID)
	if err != nil {
		return false, err
	}
	return !slices.ContainsFunc(def.Sections, func(x Section) bool { return x.FilledBy == "team" }), nil
}

func (s *Service) answersPlan(ctx context.Context, tx pgx.Tx, r *reviewRow) (answersPlan, error) {
	ev, def, err := s.evaluate(ctx, tx, r)
	if err != nil {
		return answersPlan{}, err
	}
	n, err := reviewsql.New(tx).PrescriptionCounts(ctx, r.ID)
	if err != nil {
		return answersPlan{}, err
	}
	return planAnswersClose(def, ev, r.Outcomes, int(n.Proposed+n.Accepted)), nil
}

// closeByAnswers è la reazione all'invio. Sta dopo le regole della fase, e non dentro, perché porta la valutazione
// ancora avanti: le altre regole d'ingresso della fase «inviata» devono aver già finito.
func (s *Service) closeByAnswers(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	if ev.Element.TypeKey != TypeKey {
		return nil
	}
	r, err := s.loadReview(ctx, tx, ev.Element.ID, true)
	if errors.Is(err, engine.ErrNotFound) {
		return nil
	}
	if err != nil || r.AnswersClose != closePending {
		return err
	}
	plan, err := s.answersPlan(ctx, tx, r)
	if err != nil {
		return err
	}
	if plan.Why == "" {
		closed, err := attempt(ctx, tx, func(tx pgx.Tx) error { return s.concludeByAnswers(ctx, tx, ev.Actor, ev.Element, r, plan) })
		if err != nil || closed {
			return err
		}
		plan.Why = closeBlocked
	}
	return s.handToTeam(ctx, tx, ev.Actor, r, plan.Why)
}

// attempt esegue fn in un punto di salvataggio. Un rifiuto (una regola, un permesso) annulla solo ciò che fn ha fatto
// e restituisce false; gli altri errori fermano tutto.
func attempt(ctx context.Context, tx pgx.Tx, fn func(tx pgx.Tx) error) (bool, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return false, err
	}
	if err := fn(sp); err != nil {
		if rbErr := sp.Rollback(ctx); rbErr != nil {
			return false, rbErr
		}
		var ve *engine.ValidationError
		if errors.As(err, &ve) || errors.Is(err, engine.ErrForbidden) {
			return false, nil
		}
		return false, err
	}
	return true, sp.Commit(ctx)
}

// concludeByAnswers fa ciò che fa Decide, senza una persona che decide: l'esito, la fase conclusiva, il registro, la
// storia, i campi di uscita con le regole «review:<tipo>» e l'avviso a chi compila.
func (s *Service) concludeByAnswers(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, r *reviewRow, plan answersPlan) error {
	q, o := reviewsql.New(tx), plan.Outcome
	if err := q.SetAnswersClose(ctx, reviewsql.SetAnswersCloseParams{ElementID: r.ID, AnswersClose: new(closeDone)}); err != nil {
		return err
	}
	if err := q.AcceptProposedPrescriptions(ctx, r.ID); err != nil {
		return err
	}
	accepted, err := q.AcceptedPrescriptionCount(ctx, r.ID)
	if err != nil {
		return err
	}
	if err := s.reachConclusion(ctx, tx, actor, el, r, o); err != nil {
		return err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "review.close_by_answers", EntityType: TypeKey, EntityID: r.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		answersAudit{Outcome: o.Key, Proposed: plan.Proposed, Percent: plan.Percent, Prescriptions: int(accepted)}); err != nil {
		return err
	}
	if err := s.requestActivity(ctx, tx, actor, r, "decided", decidedEvent{reviewHead: r.head(), Outcome: o.Label, Polarity: o.Polarity,
		Prescriptions: int(accepted), ByAnswers: true}); err != nil {
		return err
	}
	if err := s.writeOutputs(ctx, tx, actor, r, o, plan.Proposed); err != nil {
		return err
	}
	return s.notifyOwners(ctx, tx, actor, r, "decided", o.Label)
}

// reachConclusion registra l'esito e porta la valutazione alla fase conclusiva. Se il suo processo ci arriva solo
// dall'esame del team, passa di lì senza fermarsi.
func (s *Service) reachConclusion(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, r *reviewRow, o *Outcome) error {
	conclude := func(tx pgx.Tx) error {
		if err := reviewsql.New(tx).ConcludeReview(ctx, reviewsql.ConcludeReviewParams{ElementID: r.ID, Outcome: &o.Key, OutcomeLabel: &o.Label,
			OutcomePolarity: &o.Polarity}); err != nil {
			return err
		}
		return s.moveToFinalPhase(ctx, tx, actor, el, r, closedByAnswersNote)
	}
	if done, err := attempt(ctx, tx, conclude); err != nil || done {
		return err
	}
	exam, err := s.eng.EntryPhaseWithAction(ctx, tx, el, ActionStage, StageExam)
	if err != nil {
		return err
	}
	if exam != "" {
		if _, err := s.eng.Transition(ctx, tx, actor, el.ID, exam, closedByAnswersNote, engine.TransitionOpts{System: true}); err != nil {
			return err
		}
	}
	return conclude(tx)
}

// handToTeam consegna al team la valutazione che non si è potuta chiudere da sola: da qui parte il suo termine, e solo
// adesso il team lo viene a sapere.
func (s *Service) handToTeam(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, why string) error {
	q := reviewsql.New(tx)
	due := orgCal(ctx, tx).AddWorkdays(s.today(), r.SLADays)
	if err := q.SubmitReview(ctx, reviewsql.SubmitReviewParams{ElementID: r.ID, Stage: r.Stage, DueOn: due}); err != nil {
		return err
	}
	if err := q.SetAnswersClose(ctx, reviewsql.SetAnswersCloseParams{ElementID: r.ID, AnswersClose: &why}); err != nil {
		return err
	}
	if err := s.requestActivity(ctx, tx, actor, r, "answers_to_team", answersToTeamEvent{reviewHead: r.head(), Why: why}); err != nil {
		return err
	}
	if err := setUnitRole(ctx, tx, actor, r.ID, RoleTeam, r.UnitID); err != nil {
		return err
	}
	if r.UnitID == "" {
		if err := tellAdmins(ctx, tx, actor, r.ID, openedNotice{Event: "unassigned", Team: r.Team, Type: r.TypeName}); err != nil {
			return err
		}
	}
	return s.notifyTeam(ctx, tx, actor, r, "submitted")
}

// AnswersClose dice, per i tipi senza nessuno che decide, come finisce la valutazione. Mentre si compila è ciò che
// succederà inviandola adesso: l'esito con cui si chiude, oppure perché la esaminerà il team. Dopo, ciò che è successo.
type AnswersClose struct {
	Closed  bool     `json:"closed"`
	Outcome *Outcome `json:"outcome"`
	// Why: perché la esamina il team (missing, no_score, no_outcome, directives, no_directives, blocked).
	Why string `json:"why,omitempty"`
	// SendTo: la fase che invia la valutazione, per dire sul suo pulsante che la chiude. Solo mentre si compila.
	SendTo string `json:"send_to,omitempty"`
}

// answersCloseView restituisce nil se la valutazione la decide una persona.
func (s *Service) answersCloseView(ctx context.Context, tx pgx.Tx, el *engine.Element, r *reviewRow) (*AnswersClose, error) {
	if r.AnswersClose != "" {
		if r.AnswersClose == closeDone {
			return &AnswersClose{Closed: true}, nil
		}
		return &AnswersClose{Why: r.AnswersClose}, nil
	}
	if !closesByAnswers(r) {
		return nil, nil
	}
	plan, err := s.answersPlan(ctx, tx, r)
	if err != nil {
		return nil, err
	}
	out := &AnswersClose{Outcome: plan.Outcome, Why: plan.Why}
	for _, stage := range []string{StageSubmitted, StageExam} {
		if out.SendTo, err = s.eng.EntryPhaseWithAction(ctx, tx, el, ActionStage, stage); err != nil || out.SendTo != "" {
			return out, err
		}
	}
	return out, nil
}
