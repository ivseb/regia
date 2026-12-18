package engine

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// LastStateChange dice quando l'elemento ha cambiato fase l'ultima volta (nil se non è mai successo).
func LastStateChange(ctx context.Context, tx pgx.Tx, elementID string) (*time.Time, error) {
	var last *time.Time
	err := tx.QueryRow(ctx, `select max(created_at) from activities where element_id = $1 and kind = 'state'`, elementID).Scan(&last)
	return last, err
}
