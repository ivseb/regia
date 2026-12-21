package report

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/report/internal/reportsql"
)

// LatestStatusReportID dà l'id dell'ultimo status report dell'elemento per fine periodo («» se non ce ne sono).
func LatestStatusReportID(ctx context.Context, tx pgx.Tx, elementID string) (string, error) {
	return reportsql.New(tx).LatestStatusReportID(ctx, elementID)
}
