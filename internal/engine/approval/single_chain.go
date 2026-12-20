package approval

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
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
	rows, err := tx.Query(ctx, `update approval_steps n set decision = 'skipped', comment = $3
		where n.request_id = $1 and n.decision = 'pending' and exists (
			select 1 from approval_steps b where b.request_id = $2 and b.decision in ('approved', 'approved_with_conditions')
			  and ((n.approver_role_key is not null and b.approver_role_key = n.approver_role_key)
			    or (n.approver_body_id is not null and b.approver_body_id = n.approver_body_id)
			    or (n.approver_member_id is not null and (b.approver_member_id = n.approver_member_id or b.decided_by = n.approver_member_id))))
		returning n.id::text`, reqID, srcID, note)
	if err != nil {
		return nil, nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, nil, err
	}
	if covered, err = coveredNames(ctx, tx, `st.id = any($1::uuid[])`, ids); err != nil {
		return nil, nil, err
	}
	remaining, err = coveredNames(ctx, tx, `st.request_id = $1::uuid and st.decision = 'pending'`, reqID)
	return covered, remaining, err
}

// coveredNames elenca come nomi leggibili gli approvatori dei passi scelti dal filtro ($1 = ids dei passi o richiesta).
func coveredNames(ctx context.Context, tx pgx.Tx, where string, arg any) ([]string, error) {
	rows, err := tx.Query(ctx, `select coalesce(m.display_name, b.name, r.name, st.approver_role_key, '')
		from approval_steps st
		left join members m on m.tenant_id = st.tenant_id and m.id = st.approver_member_id
		left join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id
		left join roles r on r.tenant_id = st.tenant_id and r.key = st.approver_role_key
		where `+where+` order by st.ordinal, st.id`, arg)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// markTogether scrive una richiesta appena creata come chiusa insieme a un'altra catena: i passi risultano
// «non necessari» con la nota come commento (si legge nella scheda), la cronologia e il registro dicono perché.
func (s *Service) markTogether(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, reqID, stage, note string, steps int) error {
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

// recordPartial dice chi è stato coperto dall'approvazione del budget e chi deve ancora decidere.
func (s *Service) recordPartial(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, reqID, stage, note string, covered, remaining []string) error {
	if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "approval", "together_partial",
		map[string]any{"request_id": reqID, "comment": note, "covered": covered, "remaining": remaining}, nil); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "approval.together_partial", EntityType: "approval_request", EntityID: reqID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"element_id": elementID, "stage": stage, "note": note, "covered": covered, "remaining": remaining}})
}

// CloseTogether applica l'approvazione del budget (richiesta srcID) alla richiesta di processo ancora in
// attesa dell'elemento (se c'è): salta solo i passi di chi ha approvato il budget. Se non ne resta nessuno,
// chiude la richiesta come approvata, con la nota, e fa proseguire l'elemento come dopo un'approvazione
// normale; altrimenti la richiesta resta in attesa degli altri. Restituisce false se non c'era nulla da
// chiudere.
func (s *Service) CloseTogether(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, srcID, note string) (bool, error) {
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
	var prev *int
	if err := tx.QueryRow(ctx, `select min(ordinal) from approval_steps where request_id = $1 and decision = 'pending'`, reqID).Scan(&prev); err != nil {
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
		if _, err := tx.Exec(ctx, "select approval_refresh_assignees($1)", reqID); err != nil {
			return false, err
		}
		if err := climbBlockedSteps(ctx, tx, actor, reqID); err != nil {
			return false, err
		}
		if err := s.recordPartial(ctx, tx, actor, elementID, reqID, stage, note, covered, remaining); err != nil {
			return false, err
		}
		before := 0 // avvisa i nuovi attivi solo se il passo attivo è cambiato
		if prev != nil {
			before = *prev
		}
		return true, notify.ApprovalActive(ctx, tx, actor.MemberID, reqID, before)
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
