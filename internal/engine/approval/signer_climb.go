package approval

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Un passo che chiede un ruolo e diventa attivo può trovare al suo livello solo persone che non possono
// firmare: chi ha preparato o chiesto l'approvazione, chi ne ha deciso un altro passo, o chi è assente e
// ha come sostituto una di queste persone. Il passo allora sale al primo livello sopra (reparto,
// direzione, organizzazione) dove almeno una persona può firmare, e lo dice sul passo e nel registro. Se
// nessun livello ha qualcuno che può firmare il passo resta dov'era, fermo col motivo di sempre. Le
// assenze senza separazione dei compiti non fanno salire niente: le copre la sostituzione.

// climbBlockedSteps fa salire i passi di ruolo attivi della richiesta in cui nessuno può firmare. Si
// chiama dopo approval_refresh_assignees, quando un passo diventa attivo.
func climbBlockedSteps(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqID string) error {
	rows, err := tx.Query(ctx, `select st.id, st.approver_role_key, rq.element_id::text,
		coalesce(st.approver_level, 'element'), coalesce(st.approver_level_unit_id::text, '')
		from approval_steps st
		join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
		where st.request_id = $1 and rq.status = 'pending' and rq.element_id is not null
		  and st.decision = 'pending' and st.approver_role_key is not null and st.approver_level is not null
		  and st.ordinal = (select min(o.ordinal) from approval_steps o where o.request_id = $1 and o.decision = 'pending')`, reqID)
	if err != nil {
		return err
	}
	type roleStep struct {
		id, role, element string
		level             signerLevel
	}
	steps, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (roleStep, error) {
		var s roleStep
		err := r.Scan(&s.id, &s.role, &s.element, &s.level.Level, &s.level.UnitID)
		return s, err
	})
	if err != nil || len(steps) == 0 {
		return err
	}
	climbed := false
	for _, s := range steps {
		ok, err := climbStep(ctx, tx, actor, reqID, s.id, s.element, s.role, s.level)
		if err != nil {
			return err
		}
		climbed = climbed || ok
	}
	if !climbed {
		return nil
	}
	_, err = tx.Exec(ctx, "select approval_refresh_assignees($1)", reqID)
	return err
}

// climbStep prova i livelli sopra quello del passo, dal più vicino; dice se il passo è salito.
func climbStep(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqID, stepID, elementID, role string, from signerLevel) (bool, error) {
	if ok, err := someoneCanSign(ctx, tx, stepID); err != nil || ok {
		return false, err
	}
	levels, err := signerLevelsAbove(ctx, tx, elementID, role, from)
	if err != nil {
		return false, err
	}
	for _, lv := range levels {
		if err := setStepLevel(ctx, tx, stepID, lv); err != nil {
			return false, err
		}
		ok, err := someoneCanSign(ctx, tx, stepID)
		if err != nil {
			return false, err
		}
		if !ok {
			continue
		}
		if _, err := tx.Exec(ctx, `update approval_steps set approver_level_from = $2, approver_level_from_unit_id = $3 where id = $1`,
			stepID, from.Level, sqlval.Nullable(from.UnitID)); err != nil {
			return false, err
		}
		return true, audit.Append(ctx, tx, audit.Event{Action: "approval.step.climbed", EntityType: "approval_step", EntityID: stepID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
			Payload: map[string]any{"request_id": reqID, "element_id": elementID, "role": role,
				"before": map[string]any{"level": from.Level, "unit_id": sqlval.Nullable(from.UnitID)},
				"after":  map[string]any{"level": lv.Level, "unit_id": sqlval.Nullable(lv.UnitID)}}})
	}
	return false, setStepLevel(ctx, tx, stepID, from)
}

func setStepLevel(ctx context.Context, tx pgx.Tx, stepID string, lv signerLevel) error {
	_, err := tx.Exec(ctx, `update approval_steps set approver_level = $2, approver_level_unit_id = $3 where id = $1`,
		stepID, lv.Level, sqlval.Nullable(lv.UnitID))
	return err
}

// signerLevelsAbove: i livelli con qualcuno che ha il ruolo, oltre quello dato, dal più vicino.
func signerLevelsAbove(ctx context.Context, tx pgx.Tx, elementID, role string, from signerLevel) ([]signerLevel, error) {
	rows, err := tx.Query(ctx, `select level, coalesce(unit_id::text, '') from role_signer_levels($1::uuid, $2) order by ord`, elementID, role)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (signerLevel, error) {
		var lv signerLevel
		err := r.Scan(&lv.Level, &lv.UnitID)
		return lv, err
	})
	if err != nil {
		return nil, err
	}
	for i, lv := range all {
		if lv == from {
			return all[i+1:], nil
		}
	}
	return nil, nil
}

// someoneCanSign: tra chi può decidere il passo c'è almeno una persona non esclusa, presente o sostituita
// da qualcuno che a sua volta non è escluso. Un passo senza nessuno non è bloccato dalla separazione.
func someoneCanSign(ctx context.Context, tx pgx.Tx, stepID string) (bool, error) {
	rows, err := tx.Query(ctx, `select c.member_id::text from (`+candidatesSQL+`) c(member_id)`, stepID)
	if err != nil {
		return false, err
	}
	candidates, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(candidates) == 0 {
		return true, err
	}
	for _, c := range candidates {
		ok, err := canSignOrCovered(ctx, tx, stepID, c)
		if err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

// canSignOrCovered: il membro può firmare il passo o, se è assente, lo può fare un suo sostituto.
func canSignOrCovered(ctx context.Context, tx pgx.Tx, stepID, memberID string) (bool, error) {
	why, err := excludedWhy(ctx, tx, stepID, memberID)
	if err != nil || why != "" {
		return false, err
	}
	rows, err := tx.Query(ctx, `select d.to_member_id::text from delegations d
		where d.from_member_id = $1 and d.scope in ('approvals', 'all') and now() between d.valid_from and d.valid_to`, memberID)
	if err != nil {
		return false, err
	}
	substitutes, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(substitutes) == 0 {
		return true, err
	}
	for _, sub := range substitutes {
		why, err := excludedWhy(ctx, tx, stepID, sub)
		if err != nil || why == "" {
			return why == "" && err == nil, err
		}
	}
	return false, nil
}
