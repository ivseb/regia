package demand

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/demand/internal/requestsql"
)

// Origin è la Discovery da cui una richiesta è nata, o che l'ha arricchita.
type Origin struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// OriginOf trova la Discovery della richiesta. Restituisce nil se non ce n'è una, o se chi legge non può aprirla: il
// titolo di una Discovery altrui non si mostra.
func OriginOf(ctx context.Context, tx pgx.Tx, elementID string) (*Origin, error) {
	row, err := requestsql.New(tx).RequestOrigin(ctx, elementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &Origin{ID: row.ID, Title: row.Title}, nil
}
