package demand

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/demand/internal/requestsql"
)

// ApprovedBudget sono i soldi che la richiesta ha: il budget approvato con gli anni promessi; nullo se non ce n'è uno.
func ApprovedBudget(ctx context.Context, tx pgx.Tx, elementID string) (*int64, error) {
	b, err := requestsql.New(tx).ApprovedBudget(ctx, elementID)
	if err != nil || !b.Approved {
		return nil, err
	}
	return &b.Cents, nil
}

// ApprovedMoney è l'importo approvato di una richiesta già approvata (nullo se non lo è). Il budget, quando c'è, vince
// sull'importo firmato con l'approvazione: la campagna o chi firma il budget possono averne dato un altro.
func ApprovedMoney(ctx context.Context, tx pgx.Tx, elementID string) (*int64, error) {
	signed, err := ApprovedAmount(ctx, tx, elementID)
	if err != nil || signed == nil {
		return nil, err
	}
	budget, err := ApprovedBudget(ctx, tx, elementID)
	if err != nil || budget == nil {
		return signed, err
	}
	return budget, nil
}
