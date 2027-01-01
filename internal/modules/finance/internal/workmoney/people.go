package workmoney

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/finance/internal/budgetsql"
	"regia/internal/platform/rbac"
)

// businessRoles: chi, sulla richiesta, parla per il business.
var businessRoles = []string{"requester", "sponsor", "business_owner"}

// Tell avvisa chi aspetta i soldi di un lavoro: chi ha aperto la richiesta e chi ne parla per il business, chi la cura, chi
// guida i progetti che ne nascono; also sono altre persone da avvisare. Una persona riceve un avviso solo, sull'elemento che segue.
func Tell(ctx context.Context, tx pgx.Tx, a engine.Actor, elementID string, also []string, payload any) error {
	items, err := budgetsql.New(tx).WorkPeople(ctx, elementID)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	send := func(elementID string, who []string) error {
		n := notify.Notice{Kind: notify.KindBudget, ElementID: elementID, ActorID: a.MemberID}
		for _, m := range who {
			if m != "" && !seen[m] {
				seen[m], n.Members = true, append(n.Members, m)
			}
		}
		_, err := notify.EmitPayload(ctx, tx, n, payload)
		return err
	}
	for _, it := range items {
		who, err := peopleOf(ctx, tx, it)
		if err != nil {
			return err
		}
		if err := send(it.ID, who); err != nil {
			return err
		}
	}
	return send(elementID, also)
}

func peopleOf(ctx context.Context, tx pgx.Tx, it budgetsql.WorkPeopleRow) ([]string, error) {
	var out []string
	caps := engine.CapPlans
	if it.TypeKey == "business_request" {
		caps = engine.CapEditsDemand
		if it.ReporterID != nil {
			out = append(out, *it.ReporterID)
		}
	}
	roles, err := engine.RolesWith(ctx, tx, caps)
	if err != nil {
		return nil, err
	}
	if it.TypeKey == "business_request" {
		roles = append(roles, businessRoles...)
	}
	ids, _, err := engine.RoleHolders(ctx, tx, it.ID, roles)
	return append(out, ids...), err
}

// TellReturned avvisa che il budget di un lavoro è stato respinto o rinviato, con il motivo.
func TellReturned(ctx context.Context, tx pgx.Tx, a engine.Actor, elementID string, preparedBy *string, outcome string, cents int64, reason string) error {
	event := notify.BudgetRejectedEvent
	if outcome == "deferred" {
		event = notify.BudgetDeferredEvent
	}
	var also []string
	if preparedBy != nil {
		also = append(also, *preparedBy)
	}
	return Tell(ctx, tx, a, elementID, also, struct {
		Event       string `json:"event"`
		AmountCents int64  `json:"amount_cents"`
		Note        string `json:"note,omitempty"`
	}{event, cents, reason})
}

// TellFreed avvisa chi gestisce i budget, e chi segue il fondo che li aveva dati, che un lavoro chiuso ha lasciato dei soldi.
func TellFreed(ctx context.Context, tx pgx.Tx, a engine.Actor, elementID string, elementIDs []string, cents int64) error {
	if cents <= 0 {
		return nil
	}
	who, err := Keepers(ctx, tx)
	if err != nil {
		return err
	}
	owners, err := budgetsql.New(tx).FundOwnersOf(ctx, elementIDs)
	if err != nil {
		return err
	}
	who = append(who, owners...)
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindBudget, ElementID: elementID, ActorID: a.MemberID, Members: who}, struct {
		Event       string `json:"event"`
		AmountCents int64  `json:"amount_cents"`
	}{notify.BudgetFreedEvent, cents})
	return err
}

// Keepers: chi gestisce i budget; se non lo fa nessuno, chi amministra.
func Keepers(ctx context.Context, tx pgx.Tx) ([]string, error) {
	for _, perm := range []string{rbac.FinanceWrite, rbac.All} {
		ids, err := budgetsql.New(tx).MembersWithPermission(ctx, perm)
		if err != nil || len(ids) > 0 {
			return ids, err
		}
	}
	return nil, nil
}
