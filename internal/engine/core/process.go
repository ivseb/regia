package core

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// FactsFunc aggiunge ai fatti di un elemento quelli del modulo (es. stima e driver della domanda).
type FactsFunc func(ctx context.Context, tx pgx.Tx, el *Element, f Facts) error
