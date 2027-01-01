package todo

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/todo/internal/todosql"
)

const (
	// MoneyAskKind: servono altri soldi per un lavoro e la nuova versione del budget non è partita da sola.
	MoneyAskKind = "money_ask"
	// MoneyHeldKind: il progetto è annullato e la richiesta tiene fermi i suoi soldi.
	MoneyHeldKind = "money_held"
	// PlanDaysKind: il business ha dato più giorni e il piano non li ha ancora.
	PlanDaysKind = "plan_days"
)

// Blocked è il motivo per cui una voce è ferma: il codice dell'errore e i suoi parametri, da tradurre a schermo.
type Blocked struct {
	Code string `json:"code"`
	// Params: i valori del messaggio, diversi per ogni errore; detail è il testo di riserva.
	Params map[string]string `json:"params,omitempty"`
}

// HeldMoney: le richieste curate dall'attore che tengono fermi i soldi di un progetto annullato.
func HeldMoney(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Item, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	roles, err := engine.RolesWith(ctx, tx, engine.CapEditsDemand)
	if err != nil {
		return nil, err
	}
	rows, err := todosql.New(tx).HeldMoney(ctx, todosql.HeldMoneyParams{MemberID: actor.MemberID, Roles: roles, Admin: engine.ActsAsAdmin(actor)})
	out := make([]Item, len(rows))
	for i, r := range rows {
		out[i] = Item{Kind: MoneyHeldKind, ID: r.ID, Key: r.Ref, Title: r.Title, State: r.State, Context: r.ProjectTitle, ContextKey: r.ProjectKey, ContextID: r.ProjectID,
			Amount: &r.Cents, Since: &r.Since}
	}
	return out, err
}

// DaysToPlan: i progetti guidati dall'attore che hanno più giorni dal business e un piano ancora da aggiornare.
func DaysToPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Item, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	roles, err := engine.RolesWith(ctx, tx, engine.CapPlans)
	if err != nil {
		return nil, err
	}
	rows, err := todosql.New(tx).DaysToPlan(ctx, todosql.DaysToPlanParams{MemberID: actor.MemberID, Roles: roles})
	out := make([]Item, len(rows))
	for i, r := range rows {
		out[i] = Item{Kind: PlanDaysKind, ID: r.ID, Key: r.Ref, Title: r.Title, Days: int(r.Days), Note: r.Note, By: r.DecidedBy, Since: r.DecidedAt}
	}
	return out, err
}
