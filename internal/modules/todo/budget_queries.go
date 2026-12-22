package todo

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/demand"
	"regia/internal/modules/todo/internal/todosql"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Gli eventi e i tempi della richiesta «Chiedi il budget alla finanza».
const (
	BudgetAskEvent = "budget_requested"
	BudgetAskAgain = 24 * time.Hour
	// BudgetKind: la voce di «Da fare» per chi prepara il budget.
	BudgetKind = "budget"
)

// BudgetAskedRecently dice se per l'elemento è già partita una richiesta di budget nell'ultimo periodo.
func BudgetAskedRecently(ctx context.Context, tx pgx.Tx, elementID string) (bool, error) {
	return todosql.New(tx).BudgetAskedRecently(ctx, todosql.BudgetAskedRecentlyParams{
		ElementID: elementID, Kind: notify.KindBudget, Event: BudgetAskEvent, Secs: BudgetAskAgain.Seconds()})
}

// BudgetPreparers: chi prepara i budget, cioè chi ha finance.write di suo (direttamente o con un
// gruppo); se nessuno, chi amministra l'organizzazione.
func BudgetPreparers(ctx context.Context, tx pgx.Tx) ([]string, error) {
	for _, perm := range []string{rbac.FinanceWrite, rbac.All} {
		ids, err := todosql.New(tx).BudgetPreparers(ctx, perm)
		if err != nil || len(ids) > 0 {
			return ids, err
		}
	}
	return nil, nil
}

// BudgetAsks: le richieste di budget arrivate all'attore, finché il budget non è inviato in
// approvazione o approvato. Una voce per elemento, con chi l'ha chiesto e da quando.
func BudgetAsks(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Item, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	asks, err := todosql.New(tx).BudgetAsks(ctx, todosql.BudgetAsksParams{MemberID: actor.MemberID, Kind: notify.KindBudget, Event: BudgetAskEvent})
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, a := range asks {
		st, err := demand.BudgetStateOf(ctx, tx, a.ID)
		if err != nil {
			return nil, err
		}
		if st.Approved || st.State == demand.BudgetSubmitted {
			continue
		}
		outcome, err := LastBudgetOutcome(ctx, tx, a.ID)
		if err != nil {
			return nil, err
		}
		note, show := BudgetAskNote(st.State, outcome)
		if !show {
			continue
		}
		at := a.CreatedAt
		out = append(out, Item{Kind: BudgetKind, ID: a.ID, Key: sqlval.Deref(a.Ref), Title: a.Title, State: a.State, By: a.RequestedBy, Since: &at, Note: note})
	}
	return out, nil
}

// BudgetAskNote decide se «Budget da preparare» resta in «Da fare» e con quale nota, secondo come
// si è chiusa l'ultima richiesta di approvazione del budget in bozza: respinto non è più da
// preparare (la decisione c'è stata), rinviato resta e lo dice, ritirato o mai inviato resta
// com'era.
func BudgetAskNote(state, outcome string) (note string, show bool) {
	switch outcome {
	case "rejected":
		return "", false
	case "deferred":
		return "deferred", true
	}
	return state, true
}

// LastBudgetOutcome: come si è chiusa l'ultima richiesta di approvazione dell'ultimo budget (non
// forecast) della richiesta, se quel budget è tornato in bozza: rejected | deferred | withdrawn,
// vuoto altrimenti. Stessa regola di Budget.LastOutcome nella finanza.
func LastBudgetOutcome(ctx context.Context, tx pgx.Tx, elementID string) (string, error) {
	out, err := todosql.New(tx).LastBudgetOutcome(ctx, elementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return out, err
}
