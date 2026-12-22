package core

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Un modulo dichiara i soli fatti che sa produrre in blocco. Le altre
// condizioni seguono ElementFacts, anche quando mescolano più moduli.
type PreviewLoader struct {
	Keys []string
	Load func(context.Context, pgx.Tx, []string, map[string]Facts) error
}
