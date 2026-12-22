package collab

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/collab/internal/collabsql"
)

// LatestAttachmentID dà l'id dell'ultimo allegato non rimosso dell'elemento («» se non ce ne sono).
func LatestAttachmentID(ctx context.Context, tx pgx.Tx, elementID string) (string, error) {
	return collabsql.New(tx).LatestAttachmentID(ctx, elementID)
}
