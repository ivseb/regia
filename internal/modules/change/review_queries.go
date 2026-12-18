package change

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ScopeReviewIDs dà, tra le change indicate, quelle con un riesame del perimetro in corso.
func ScopeReviewIDs(ctx context.Context, tx pgx.Tx, elementIDs []string) ([]string, error) {
	rows, err := tx.Query(ctx, `select element_id::text from changes where element_id=any($1::uuid[]) and scope_review<>''`, elementIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
