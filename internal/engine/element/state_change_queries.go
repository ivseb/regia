package element

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/elementsql"
)

// LastStateChange dice quando l'elemento ha cambiato fase l'ultima volta (nil se non è mai successo).
func LastStateChange(ctx context.Context, tx pgx.Tx, elementID string) (*time.Time, error) {
	return elementsql.New(tx).LastStateChange(ctx, elementID)
}
