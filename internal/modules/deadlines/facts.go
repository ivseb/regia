package deadlines

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/deadlines/internal/deadlinessql"
)

// RatificationDenied dice se un organo ha rifiutato di ratificare una decisione presa fuori seduta sull'elemento: è il
// fatto «ratification_denied» che i moduli espongono alle regole di processo e di «Chi approva».
func RatificationDenied(ctx context.Context, tx pgx.Tx, elementID string) (bool, error) {
	n, err := deadlinessql.New(tx).RatificationDenied(ctx, elementID)
	return n > 0, err
}
