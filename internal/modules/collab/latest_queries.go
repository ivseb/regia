package collab

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// LatestAttachmentID dà l'id dell'ultimo allegato non rimosso dell'elemento («» se non ce ne sono).
func LatestAttachmentID(ctx context.Context, tx pgx.Tx, elementID string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `select coalesce((select id::text from attachments where element_id=$1 and removed_at is null order by created_at desc,id limit 1),'')`, elementID).Scan(&id)
	return id, err
}
