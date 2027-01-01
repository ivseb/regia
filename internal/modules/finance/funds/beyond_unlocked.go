package funds

import (
	"context"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
	"regia/internal/modules/finance"
	"regia/internal/modules/finance/internal/allocsql"
	"regia/internal/modules/finance/internal/budgetsql"
	"regia/internal/platform/rbac"
)

// beyondUnlockedNotice è il contenuto dell'avviso di spesa oltre lo sbloccato.
type beyondUnlockedNotice struct {
	Event         string `json:"event"`
	ElementID     string `json:"element_id"`
	Key           string `json:"key"`
	Title         string `json:"title"`
	UnlockedCents int64  `json:"unlocked_cents"`
	SpentCents    int64  `json:"spent_cents"`
}

// leadRoles: chi guida il progetto.
var leadRoles = []string{"project_manager"}

// NoteBeyondUnlocked avvisa chi governa il budget e chi guida il progetto quando si è speso più di quanto è stato sbloccato. La
// spesa resta registrata: le fatture arrivano comunque. Si avvisa una volta per ogni importo sbloccato, non a ogni fattura.
func NoteBeyondUnlocked(ctx context.Context, tx pgx.Tx, ids []string, t *finance.Totals) error {
	if t == nil || t.ApprovedCents == nil || t.ActualCents <= 0 {
		return nil
	}
	q := allocsql.New(tx)
	u, err := q.UnlockedOf(ctx, ids[0])
	if err != nil || !u.InParts {
		return err
	}
	unlocked := min(u.Cents, *t.ApprovedCents)
	if t.ActualCents <= unlocked {
		return nil
	}
	who := u.Owners
	if len(who) == 0 {
		if who, err = budgetWriters(ctx, tx); err != nil {
			return err
		}
	}
	// Oltre tutto il budget approvato chi guida il progetto riceve già l'avviso di sforamento, che dice di più.
	if t.OverrunCents == nil {
		leads, err := finance.HoldersOf(ctx, tx, ids[:1], leadRoles)
		if err != nil {
			return err
		}
		who = append(slices.Clone(who), leads...)
	}
	slices.Sort(who)
	fresh, err := q.OverrunFreshRecipients(ctx, allocsql.OverrunFreshRecipientsParams{Members: slices.Compact(who), Kind: notify.KindBudget,
		Event: notify.BeyondUnlockedEvent, ElementID: ids[0], Threshold: "unlocked_cents", Cents: strconv.FormatInt(unlocked, 10)})
	if err != nil || len(fresh) == 0 {
		return err
	}
	head, err := q.OverrunTitle(ctx, ids[0])
	if err != nil {
		return err
	}
	_, err = notify.EmitDirectPayload(ctx, tx, notify.KindBudget, fresh, beyondUnlockedNotice{Event: notify.BeyondUnlockedEvent, ElementID: ids[0],
		Key: head.Ref, Title: head.Title, UnlockedCents: unlocked, SpentCents: t.ActualCents})
	return err
}

// budgetWriters: chi governa il budget dell'organizzazione; se non c'è nessuno, chi amministra.
func budgetWriters(ctx context.Context, tx pgx.Tx) ([]string, error) {
	for _, perm := range []string{rbac.FinanceWrite, rbac.All} {
		if ids, err := budgetsql.New(tx).MembersWithPermission(ctx, perm); err != nil || len(ids) > 0 {
			return ids, err
		}
	}
	return nil, nil
}
