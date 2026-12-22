package testmgmt

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/testmgmt/internal/testsql"
	"slices"
)

// Il permesso locale vale per la singola operazione sul caso assegnato.
// La verifica viene ripetuta anche se l'esecuzione era già aperta.
func runActor(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, byRun bool) (engine.Actor, error) {
	if a.Has(PermWrite) && a.Has(PermExecute) {
		return a, nil
	}
	scope, err := testsql.New(tx).RunActorScope(ctx, testsql.RunActorScopeParams{MemberID: a.MemberID, ByRun: byRun, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return a, engine.ErrForbidden
	}
	if err != nil {
		return a, err
	}
	if a.Has(PermExecute) && (scope.Assigned || scope.Free) {
		return a, nil
	}
	if scope.Assigned && scope.Local {
		a.Permissions = append(slices.Clone(a.Permissions), PermExecute, "element.read")
		return a, nil
	}
	return a, engine.ErrForbidden
}

// Il testo dei passi e le note del tecnico rimangono nel piano dei test.
// Con l'area si condivide la sola segnalazione sul medesimo elemento.
func shareStepBug(ctx context.Context, tx pgx.Tx, a engine.Actor, v *RunView, bug *engine.Element, st RunStep) error {
	if v.Cycle == nil || v.ItemID == nil || bug.Confidential {
		return nil
	}
	err := testsql.New(tx).ShareStepBug(ctx, testsql.ShareStepBugParams{MemberID: a.MemberID, Observed: st.Actual, Expected: st.Expected,
		BugID: bug.ID, ItemID: *v.ItemID, CycleID: v.Cycle.ID})
	if err != nil {
		return err
	}
	return trackStepBug(ctx, tx, a, v, bug.ID)
}

func trackStepBug(ctx context.Context, tx pgx.Tx, a engine.Actor, v *RunView, bug string) error {
	if v.Cycle == nil || v.ItemID == nil {
		return nil
	}
	q := testsql.New(tx)
	if err := q.TrackDefectCycle(ctx, testsql.TrackDefectCycleParams{BugID: bug, CycleID: v.Cycle.ID}); err != nil {
		return err
	}
	if err := q.AddDefectCheck(ctx, testsql.AddDefectCheckParams{BugID: bug, MemberID: a.MemberID, ItemID: *v.ItemID}); err != nil {
		return err
	}
	return checkCycleUnlocked(ctx, tx, v.Cycle.ID)
}

func checkCycleUnlocked(ctx context.Context, tx pgx.Tx, id string) error {
	locked, err := testsql.New(tx).CycleIsLocked(ctx, id)
	if err == nil && locked {
		return engine.ErrConflict
	}
	return err
}
