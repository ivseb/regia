package visibility

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/controlsql"
	"regia/internal/engine/internal/visibilitysql"
)

// ConfidentialHiddenFrom dice quali tra i membri indicati non possono vedere almeno uno degli elementi
// (per id o per chiave) che stanno sotto una radice riservata.
func ConfidentialHiddenFrom(ctx context.Context, tx pgx.Tx, ids, refs, members []string) (map[string]bool, error) {
	out := map[string]bool{}
	hidden, err := controlsql.New(tx).ConfidentialHiddenFrom(ctx, controlsql.ConfidentialHiddenFromParams{Ids: ids, Refs: refs, Members: members})
	for _, m := range hidden {
		out[m] = true
	}
	return out, err
}

// ElementRefVisible dice se esiste un elemento attivo, non bozza, con quella chiave e visibile a chi guarda.
func ElementRefVisible(ctx context.Context, tx pgx.Tx, ref string) (bool, error) {
	return visibilitysql.New(tx).ElementRefVisible(ctx, &ref)
}
