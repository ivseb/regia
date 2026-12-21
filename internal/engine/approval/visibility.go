package approval

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/approvalsql"
)

// Chi decide vede ciò che decide. Lo sponsor che approva un budget non ha
// il permesso della finanza: prima vedeva solo «Budget 2026 · v2» e il totale. Ora chi può decidere un
// passo (anche come sostituto), chi l'ha già deciso e chi ha chiesto l'approvazione leggono ciò che
// la richiesta porta in decisione (per i budget: righe e confronto con la versione precedente).

// StepRequest dice a quale richiesta appartiene il passo e se l'attore può vederne il contenuto.
func (s *Service) StepRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, stepID string) (requestID, subject string, ok bool, err error) {
	if !engine.IsUUID(stepID) {
		return "", "", false, engine.ErrNotFound
	}
	row, err := approvalsql.New(tx).StepRequest(ctx, stepID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, engine.ErrNotFound
	}
	if err != nil {
		return "", "", false, err
	}
	requestID, subject = row.RequestID, row.Subject
	if actor.MemberID != "" && (actor.MemberID == row.RequestedBy || actor.MemberID == row.DecidedBy) {
		return requestID, subject, true, nil
	}
	if AdminDecides(actor) { // decide d'ufficio: vede ciò che decide
		return requestID, subject, true, nil
	}
	ok, _, err = mayDecideRaw(ctx, tx, stepID, actor.MemberID)
	return requestID, subject, ok, err
}
