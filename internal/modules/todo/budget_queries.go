package todo

import (
	"context"
	"errors"
	"slices"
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

// BudgetWork: il budget della propria area da dividere, poi i budget da preparare che altri aspettano.
func BudgetWork(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Item, error) {
	areas, err := AreaBudgets(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	asks, err := BudgetAsks(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	due, err := InstallmentsDue(ctx, tx, actor)
	return slices.Concat(areas, due, asks), err
}

// InstallmentKind: la voce di «Da fare» per una rata di un progetto arrivata al suo giorno e non ancora sbloccata, o per i soldi
// approvati dopo che nessuna rata contiene: in quel caso dice quanti sono.
const InstallmentKind = "installment_due"

// InstallmentsDue: le rate da sbloccare di chi segue il fondo che le paga o, se nessuno lo segue, di chi gestisce i budget.
func InstallmentsDue(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Item, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	who, err := BudgetPreparers(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := todosql.New(tx).InstallmentsDue(ctx, todosql.InstallmentsDueParams{MemberID: actor.MemberID, Prepares: slices.Contains(who, actor.MemberID)})
	out := make([]Item, len(rows))
	for i, r := range rows {
		out[i] = Item{Kind: InstallmentKind, ID: r.ID, Key: sqlval.Deref(r.Ref), Title: r.Title, Context: r.Year, Due: r.DueOn.Format(time.DateOnly)}
		if r.Outside > 0 {
			out[i].Amount = &r.Outside
		}
	}
	return out, err
}

// AreaBudgetKind: la voce di «Da fare» per chi ha ricevuto il budget di un'area e può dividerlo tra le unità sotto.
const AreaBudgetKind = "area_budget"

// AreaBudgets: i budget ricevuti dall'attore come responsabile di un'area e non ancora divisi. L'ID è quello dell'avviso:
// chi non vuole dividere lo segna come letto e la voce se ne va.
func AreaBudgets(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Item, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	rows, err := todosql.New(tx).AreaBudgets(ctx, todosql.AreaBudgetsParams{MemberID: actor.MemberID, Kind: notify.KindBudget, Event: notify.AreaAssignedEvent})
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, r := range rows {
		at, amount := r.CreatedAt, r.AmountCents
		out = append(out, Item{Kind: AreaBudgetKind, ID: r.ID, Title: r.Unit, Context: r.Period, ContextID: r.PeriodID, Amount: &amount, Since: &at})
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
