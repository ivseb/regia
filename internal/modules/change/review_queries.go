package change

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/change/internal/changemgmtsql"
)

// ScopeReviewIDs dà, tra le change indicate, quelle con un riesame del perimetro in corso.
func ScopeReviewIDs(ctx context.Context, tx pgx.Tx, elementIDs []string) ([]string, error) {
	return changemgmtsql.New(tx).ScopeReviewElementIDs(ctx, elementIDs)
}
