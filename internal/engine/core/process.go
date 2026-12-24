package core

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// FactsFunc aggiunge ai fatti di un elemento quelli del modulo (es. stima e driver della domanda).
type FactsFunc func(ctx context.Context, tx pgx.Tx, el *Element, f Facts) error

// FactsSource è un fornitore di fatti. Keys sono i soli fatti che produce, in minuscolo; vuoto se non li dichiara:
// allora si interroga sempre.
type FactsSource struct {
	Keys []string
	Fn   FactsFunc
}
