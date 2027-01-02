package approval

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/approvalsql"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Una catena sola, senza saltare nessuno in silenzio: se il budget dell'elemento è già stato
// approvato dalla sua catena, la richiesta non chiede di nuovo le persone che hanno già approvato il budget
// (stesso ruolo, stesso organo o stessa persona): i loro passi risultano «non necessari», con una nota
// leggibile. I passi di chi non ha approvato il budget restano da decidere, e la richiesta li aspetta; si
// chiude da sola, come approvata, solo se non ne resta nessuno. Vale anche al contrario: la richiesta già in
// attesa perde i passi di chi approva il budget. Chi decide se e perché (impostazione dell'organizzazione,
// budget approvato da persone) è il modulo della finanza; qui ci sono il confronto degli approvatori e la
// chiusura, con lo stesso esito di un'approvazione normale.

// Together è l'esito di TogetherFunc: la nota da scrivere e la richiesta di approvazione del budget i cui
// approvatori coprono quelli della richiesta.
type Together struct {
	Note      string
	RequestID string
}

// TogetherFunc dice se la richiesta di un processo che sta per aprirsi per l'elemento si approva già insieme
// a un'altra catena. Restituisce la nota da scrivere e la richiesta dell'altra catena (nota vuota: la
// richiesta segue la sua strada).
type TogetherFunc func(ctx context.Context, tx pgx.Tx, el *engine.Element) (Together, error)

// Together registra chi decide la chiusura insieme (la finanza).
func (s *Service) Together(fn TogetherFunc) { s.together = fn }

// coverSteps segna «saltati», con la nota, i passi ancora in attesa di reqID il cui approvatore ha già
// approvato nella richiesta srcID: stesso ruolo, stesso organo, oppure la stessa persona (indicata come
// approvatore o autrice della decisione). Restituisce chi è stato coperto e chi resta, come nomi leggibili.
func coverSteps(ctx context.Context, tx pgx.Tx, reqID, srcID, note string) (covered, remaining []string, err error) {
	q := approvalsql.New(tx)
	ids, err := q.CoverSteps(ctx, approvalsql.CoverStepsParams{RequestID: reqID, SourceID: srcID, Note: note})
	if err != nil {
		return nil, nil, err
	}
	// Nomi leggibili dei passi coperti e di quelli che restano in attesa.
	if covered, err = q.ApproverNamesOfSteps(ctx, ids); err != nil {
		return nil, nil, err
	}
	remaining, err = q.ApproverNamesPending(ctx, reqID)
	return covered, remaining, err
}

// markTogether scrive una richiesta appena creata come chiusa insieme a un'altra catena: i passi risultano
// «non necessari» con la nota come commento (si legge nella scheda), la cronologia e il registro dicono perché.
func (s *Service) markTogether(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, reqID, stage, note string, steps int) error {
	if err := approvalsql.New(tx).ApproveRequest(ctx, reqID); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "approval", "requested", requestedActivity{RequestID: reqID, Stage: stage, Steps: steps}, nil); err != nil {
		return err
	}
	return s.recordTogether(ctx, tx, actor, el.ID, reqID, stage, note)
}

func (s *Service) recordTogether(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, reqID, stage, note string) error {
	if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "approval", "decision",
		togetherActivity{Decision: "approved", Comment: note, Together: true}, nil); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "approval.together", EntityType: "approval_request", EntityID: reqID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		togetherPayload{ElementID: elementID, Stage: stage, Note: note})
}

// recordPartial dice chi è stato coperto dall'approvazione del budget e chi deve ancora decidere.
func (s *Service) recordPartial(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, reqID, stage, note string, covered, remaining []string) error {
	if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "approval", "together_partial",
		partialActivity{RequestID: reqID, Comment: note, Covered: covered, Remaining: remaining}, nil); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "approval.together_partial", EntityType: "approval_request", EntityID: reqID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		partialPayload{ElementID: elementID, Stage: stage, Note: note, Covered: covered, Remaining: remaining})
}

// CloseTogether applica l'approvazione del budget (richiesta srcID) alla richiesta di processo ancora in
// attesa dell'elemento (se c'è): salta solo i passi di chi ha approvato il budget. Se non ne resta nessuno,
// chiude la richiesta come approvata, con la nota, e fa proseguire l'elemento come dopo un'approvazione
// normale; altrimenti la richiesta resta in attesa degli altri. Restituisce false se non c'era nulla da
// chiudere.
func (s *Service) CloseTogether(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, srcID, note string) (bool, error) {
	q := approvalsql.New(tx)
	gate, err := q.PendingStageGate(ctx, &elementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	reqID, stage, policyID := gate.ID, gate.Stage, gate.PolicyID
	// Senza passi in attesa il valore è 0, come l'assenza di un passo attivo.
	prev, err := q.ActiveOrdinal(ctx, reqID)
	if err != nil {
		return false, err
	}
	covered, remaining, err := coverSteps(ctx, tx, reqID, srcID, note)
	if err != nil {
		return false, err
	}
	if len(covered) == 0 {
		return false, nil
	}
	if len(remaining) > 0 {
		if err := q.RefreshAssignees(ctx, reqID); err != nil {
			return false, err
		}
		if err := climbBlockedSteps(ctx, tx, actor, reqID); err != nil {
			return false, err
		}
		if err := s.recordPartial(ctx, tx, actor, elementID, reqID, stage, note, covered, remaining); err != nil {
			return false, err
		}
		// Avvisa i nuovi attivi solo se il passo attivo è cambiato.
		return true, notify.ApprovalActive(ctx, tx, actor.MemberID, reqID, int(prev))
	}
	if err := q.ApproveRequest(ctx, reqID); err != nil {
		return false, err
	}
	if err := q.RefreshAssignees(ctx, reqID); err != nil {
		return false, err
	}
	if err := s.recordTogether(ctx, tx, actor, elementID, reqID, stage, note); err != nil {
		return false, err
	}
	return true, s.finish(ctx, tx, actor, reqID, elementID, policyID, "stage_gate", "approved", note)
}

// Una decisione presa su molte richieste insieme (una campagna) vale anche per l'approvazione che ognuna chiederebbe da sola:
// la richiesta nasce già approvata, e quella che aspettava si chiude. A differenza della catena sola qui non
// si confrontano gli approvatori: chi ha deciso per tutte ha deciso al posto loro, e la nota lo dice.

// Decided è una decisione già presa altrove: la nota da scrivere e la persona che l'ha presa (vuota se non c'è più).
type Decided struct {
	Note string
	By   string
}

// DecidedFunc dice se il passaggio dell'elemento alla fase stage è già stato deciso altrove; nil se no.
type DecidedFunc func(ctx context.Context, tx pgx.Tx, el *engine.Element, stage string) (*Decided, error)

// DecidedElsewhere registra chi lo sa (le campagne).
func (s *Service) DecidedElsewhere(fn DecidedFunc) { s.elsewhere = fn }

// openDecided fa nascere già approvata la richiesta di fase di un elemento su cui la decisione è già stata presa; falso se non
// lo è. Non serve una regola che corrisponda, né che i suoi approvatori ci siano: non devono decidere.
func (s *Service) openDecided(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent, policyID string, amount *int64) (bool, error) {
	if s.elsewhere == nil || ev.Transition.Approval != "stage_gate" {
		return false, nil
	}
	el, stage := ev.Element, ev.To
	d, err := s.elsewhere(ctx, tx, el, stage)
	if err != nil || d == nil {
		return false, err
	}
	q := approvalsql.New(tx)
	id := db.NewID()
	if err := q.InsertRequest(ctx, approvalsql.InsertRequestParams{ID: id, ElementID: &el.ID, PolicyID: sqlval.OptionalString(policyID),
		Stage: stage, Subject: ev.Transition.Approval, AmountCents: amount, RequestedBy: sqlval.OptionalString(ev.Actor.MemberID)}); err != nil {
		return false, err
	}
	if d.By != "" {
		if err := q.InsertStep(ctx, approvalsql.InsertStepParams{ID: db.NewID(), RequestID: id, Ordinal: 1, MemberID: &d.By}); err != nil {
			return false, err
		}
		if err := q.SkipPendingWithReason(ctx, approvalsql.SkipPendingWithReasonParams{RequestID: id, Reason: &d.Note}); err != nil {
			return false, err
		}
	}
	if err := s.markTogether(ctx, tx, ev.Actor, el, id, stage, d.Note, 1); err != nil {
		return false, err
	}
	return true, s.finish(ctx, tx, ev.Actor, id, el.ID, policyID, ev.Transition.Approval, "approved", d.Note)
}

// CoverGate chiude come approvata, con la nota, la richiesta di fase verso stage che l'elemento aspetta; falso se non ce n'è.
func (s *Service) CoverGate(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, stage, note string) (bool, error) {
	gate, err := approvalsql.New(tx).PendingStageGate(ctx, &elementID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && gate.Stage != stage) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	w := withdrawInfo{id: gate.ID, elementID: elementID, subject: "stage_gate", stage: gate.Stage}
	return true, s.cover(ctx, tx, actor, w, gate.PolicyID, note)
}

// CoverRequest è CoverGate per la richiesta di un modulo (un budget) che aspetta una decisione già presa; se nel frattempo è
// stata decisa non fa niente.
func (s *Service) CoverRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, note string) error {
	w, err := loadWithdraw(ctx, tx, requestID, true)
	if err != nil || w.status != "pending" {
		return err
	}
	return s.cover(ctx, tx, actor, w, "", note)
}

func (s *Service) cover(ctx context.Context, tx pgx.Tx, actor engine.Actor, w withdrawInfo, policyID, note string) error {
	q := approvalsql.New(tx)
	if err := q.SkipPendingWithReason(ctx, approvalsql.SkipPendingWithReasonParams{RequestID: w.id, Reason: &note}); err != nil {
		return err
	}
	if err := q.ApproveRequest(ctx, w.id); err != nil {
		return err
	}
	if err := notify.ResolveApproval(ctx, tx, w.id, ""); err != nil {
		return err
	}
	if err := q.RefreshAssignees(ctx, w.id); err != nil {
		return err
	}
	if err := s.recordTogether(ctx, tx, actor, w.elementID, w.id, w.stage, note); err != nil {
		return err
	}
	return s.finish(ctx, tx, actor, w.id, w.elementID, policyID, w.subject, "approved", note)
}
