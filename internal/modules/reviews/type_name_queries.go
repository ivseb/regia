package reviews

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// TypeNameByKey dà il nome del tipo di valutazione con quella chiave.
func TypeNameByKey(ctx context.Context, tx pgx.Tx, key string) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `select name from review_types where key = $1`, key).Scan(&name)
	return name, err
}
