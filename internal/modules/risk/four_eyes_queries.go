package risk

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// MatrixName è il nome della matrice con quella chiave.
func MatrixName(ctx context.Context, tx pgx.Tx, key string) (string, error) {
	var n string
	err := tx.QueryRow(ctx, `select name from risk_matrices where key = $1`, key).Scan(&n)
	return n, err
}
