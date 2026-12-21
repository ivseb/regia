package approval

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/approvalsql"
	"regia/internal/platform/sqlval"
)

// DecidingLastStep dice a chi vuole decidere il passo stepID se può farlo (direttamente, da sostituto, d'ufficio
// o, per un passo di un organo, come presidente o segretario) e se è l'ultimo passo da decidere della richiesta,
// cioè quello che la chiude. Serve a chi prepara l'esito prima della decisione (budget: «Importo approvato»,
// finance.SetApprovedAmount). Restituisce ErrNotPending se il passo o la richiesta sono già decisi.
func (s *Service) DecidingLastStep(ctx context.Context, tx pgx.Tx, actor engine.Actor, stepID string) (requestID, subject string, last bool, err error) {
	if !engine.IsUUID(stepID) {
		return "", "", false, engine.ErrNotFound
	}
	q := approvalsql.New(tx)
	state, err := q.DecidingStepState(ctx, stepID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, engine.ErrNotFound
	}
	if err != nil {
		return "", "", false, err
	}
	requestID, subject = state.RequestID, state.Subject
	if state.Status != "pending" || state.Decision != "pending" {
		return requestID, subject, false, ErrNotPending
	}
	ok, _, _, err := mayDecideWhy(ctx, tx, stepID, actor.MemberID)
	if err != nil {
		return "", "", false, err
	}
	if !ok && !AdminDecides(actor) {
		// Presidente o segretario dell'organo a cui è assegnato il passo: registrano la decisione in seduta.
		ok, err = q.IsBodyChairOrSecretary(ctx, approvalsql.IsBodyChairOrSecretaryParams{StepID: stepID, MemberID: sqlval.OptionalString(actor.MemberID)})
		if err != nil {
			return "", "", false, err
		}
		if !ok {
			return "", "", false, engine.ErrForbidden
		}
	}
	pending, err := q.CountPendingSteps(ctx, requestID)
	if err != nil {
		return "", "", false, err
	}
	return requestID, subject, pending == 1, nil
}

// AwaitedBy dice se l'attore è tra chi attende di decidere la richiesta: può decidere uno dei suoi passi in
// attesa (direttamente o da sostituto), oppure fa parte dell'organo a cui un passo in attesa è assegnato (anche
// senza voto, come presidente o segretario). Serve a mostrare a chi decide in seduta i numeri dello stanziamento
// del budget senza dargli la lettura della finanza (finance.AllocationForDecision).
func (s *Service) AwaitedBy(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) (bool, error) {
	if actor.MemberID == "" || !engine.IsUUID(requestID) {
		return false, nil
	}
	q := approvalsql.New(tx)
	steps, err := q.PendingStepIDs(ctx, requestID)
	if err != nil {
		return false, err
	}
	for _, id := range steps {
		if ok, _, err := mayDecideRaw(ctx, tx, id, actor.MemberID); err != nil || ok {
			return ok, err
		}
		inBody, err := q.IsInBody(ctx, approvalsql.IsInBodyParams{StepID: id, MemberID: actor.MemberID})
		if err != nil {
			return false, err
		}
		if inBody {
			return true, nil
		}
	}
	return false, nil
}
