package projects

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/projects/internal/projectsql"
)

// ProjectIDsOfRequest elenca i progetti nati dalla richiesta, non eliminati, dal più vecchio.
func ProjectIDsOfRequest(ctx context.Context, tx pgx.Tx, requestID string) ([]string, error) {
	return projectsql.New(tx).ProjectIDs(ctx, requestID)
}
