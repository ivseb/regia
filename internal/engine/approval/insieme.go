package approval

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// Una catena sola (G13): se il budget dell'elemento è già stato approvato dalla sua catena, l'approvazione
// della richiesta non chiede altre decisioni e si chiude subito come approvata, con una nota leggibile.
// Vale anche al contrario: la richiesta già in attesa si chiude quando il suo budget viene approvato.
// Chi decide se e perché (impostazione dell'organizzazione, budget approvato da persone) è il modulo della
// finanza; qui c'è solo la chiusura, con lo stesso esito di un'approvazione normale.

// TogetherFunc dice se la richiesta di un processo che sta per aprirsi per l'elemento si approva già insieme
// a un'altra catena. Restituisce la nota da scrivere (vuota: la richiesta segue la sua strada).
type TogetherFunc func(ctx context.Context, tx pgx.Tx, el *engine.Element) (string, error)

// Together registra chi decide la chiusura insieme (la finanza).
func (s *Service) Together(fn TogetherFunc) { s.together = fn }

// markTogether scrive una richiesta appena creata come chiusa insieme a un'altra catena: i passi risultano
// «non necessari» con la nota come commento (si legge nella scheda), la cronologia e il registro dicono perché.
func (s *Service) markTogether(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, reqID, stage, note string, steps int) error {
	if _, err := tx.Exec(ctx, `update approval_steps set decision = 'skipped', comment = $2 where request_id = $1`, reqID, note); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update approval_requests set status = 'approved', closed_at = now() where id = $1`, reqID); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "approval", "requested", map[string]any{"request_id": reqID, "stage": stage, "steps": steps}, nil); err != nil {
		return err
	}
	return s.recordTogether(ctx, tx, actor, el.ID, reqID, stage, note)
}

func (s *Service) recordTogether(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, reqID, stage, note string) error {
	if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "approval", "decision",
		map[string]any{"decision": "approved", "comment": note, "together": true}, nil); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "approval.together", EntityType: "approval_request", EntityID: reqID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"element_id": elementID, "stage": stage, "note": note}})
}

// CloseTogether chiude come approvata, con la nota, la richiesta di processo ancora in attesa dell'elemento
// (se c'è) e fa proseguire l'elemento come dopo un'approvazione normale. Restituisce false se non c'era
// nulla da chiudere.
func (s *Service) CloseTogether(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, note string) (bool, error) {
	var reqID, stage, policyID string
	err := tx.QueryRow(ctx, `select id::text, stage, coalesce(policy_id::text, '') from approval_requests
		where element_id = $1 and subject = 'stage_gate' and status = 'pending' order by requested_at desc limit 1 for update`, elementID).
		Scan(&reqID, &stage, &policyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `update approval_steps set decision = 'skipped', comment = $2 where request_id = $1 and decision = 'pending'`, reqID, note); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `update approval_requests set status = 'approved', closed_at = now() where id = $1`, reqID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, "select approval_refresh_assignees($1)", reqID); err != nil {
		return false, err
	}
	if err := s.recordTogether(ctx, tx, actor, elementID, reqID, stage, note); err != nil {
		return false, err
	}
	return true, s.finish(ctx, tx, actor, reqID, elementID, policyID, "stage_gate", "approved", note)
}
