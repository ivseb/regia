package risk

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/risk/internal/incidentsql"
)

// MatrixName è il nome della matrice con quella chiave.
func MatrixName(ctx context.Context, tx pgx.Tx, key string) (string, error) {
	return incidentsql.New(tx).MatrixName(ctx, &key)
}
