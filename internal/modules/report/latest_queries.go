package report

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// LatestStatusReportID dà l'id dell'ultimo status report dell'elemento per fine periodo («» se non ce ne sono).
func LatestStatusReportID(ctx context.Context, tx pgx.Tx, elementID string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `select coalesce((select id::text from status_reports where element_id=$1 order by period_end desc,id limit 1),'')`, elementID).Scan(&id)
	return id, err
}
