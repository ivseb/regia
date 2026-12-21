package approval

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/approvalsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Un passo che chiede un ruolo e diventa attivo può trovare al suo livello solo persone che non possono
// firmare: chi ha preparato o chiesto l'approvazione, chi ne ha deciso un altro passo, o chi è assente e
// ha come sostituto una di queste persone. Il passo allora sale al primo livello sopra (reparto,
// direzione, organizzazione) dove almeno una persona può firmare, e lo dice sul passo e nel registro. Se
// nessun livello ha qualcuno che può firmare il passo resta dov'era, fermo col motivo di sempre. Le
// assenze senza separazione dei compiti non fanno salire niente: le copre la sostituzione.

type roleStep struct {
	id, role, element string
	level             signerLevel
}

// climbBlockedSteps fa salire i passi di ruolo attivi della richiesta in cui nessuno può firmare. Si
// chiama dopo approval_refresh_assignees, quando un passo diventa attivo.
func climbBlockedSteps(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqID string) error {
	rows, err := approvalsql.New(tx).BlockedRoleSteps(ctx, reqID)
	if err != nil || len(rows) == 0 {
		return err
	}
	steps := make([]roleStep, len(rows))
	for i, r := range rows {
		steps[i] = roleStep{id: r.ID, role: sqlval.Deref(r.ApproverRoleKey), element: r.ElementID, level: signerLevel{r.Level, r.UnitID}}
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
	return approvalsql.New(tx).RefreshAssignees(ctx, reqID)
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
		if err := approvalsql.New(tx).SetStepLevelFrom(ctx, approvalsql.SetStepLevelFromParams{StepID: stepID, LevelFrom: from.Level,
			UnitIDFrom: sqlval.OptionalString(from.UnitID)}); err != nil {
			return false, err
		}
		return true, audit.AppendPayload(ctx, tx, audit.Event{Action: "approval.step.climbed", EntityType: "approval_step", EntityID: stepID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
			levelChangePayload{RequestID: reqID, ElementID: elementID, Role: role, Before: levelRef(from), After: levelRef(lv)})
	}
	return false, setStepLevel(ctx, tx, stepID, from)
}

func setStepLevel(ctx context.Context, tx pgx.Tx, stepID string, lv signerLevel) error {
	return approvalsql.New(tx).SetStepLevel(ctx, approvalsql.SetStepLevelParams{StepID: stepID, Level: lv.Level, UnitID: sqlval.OptionalString(lv.UnitID)})
}

// signerLevelsAbove: i livelli con qualcuno che ha il ruolo, oltre quello dato, dal più vicino.
func signerLevelsAbove(ctx context.Context, tx pgx.Tx, elementID, role string, from signerLevel) ([]signerLevel, error) {
	rows, err := approvalsql.New(tx).RoleSignerLevelsAbove(ctx, approvalsql.RoleSignerLevelsAboveParams{ElementID: elementID, RoleKey: role})
	if err != nil {
		return nil, err
	}
	all := make([]signerLevel, len(rows))
	for i, r := range rows {
		all[i] = signerLevel{sqlval.Deref(r.Level), sqlval.Deref(r.UnitID)}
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
	// SQL testuale: compone candidatesSQL, condiviso con altri file e non esprimibile come query sqlc.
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
	substitutes, err := approvalsql.New(tx).ActiveDelegates(ctx, memberID)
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
