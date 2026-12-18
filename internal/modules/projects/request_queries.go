package projects

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ProjectIDsOfRequest elenca i progetti nati dalla richiesta, non eliminati, dal più vecchio.
func ProjectIDsOfRequest(ctx context.Context, tx pgx.Tx, requestID string) ([]string, error) {
	rows, err := tx.Query(ctx, `select pr.project_id::text from project_requests pr
		join elements e on e.tenant_id = pr.tenant_id and e.id = pr.project_id and e.deleted_at is null
		where pr.request_id = $1 order by pr.created_at`, requestID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
