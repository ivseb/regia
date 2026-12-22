package visibility

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/elementsql"
)

// ObjectRoles elenca i ruoli assegnabili agli oggetti, per nome.
func ObjectRoles(ctx context.Context, tx pgx.Tx) ([]NamedKey, error) {
	rows, err := elementsql.New(tx).ListObjectRoles(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]NamedKey, len(rows))
	for i, r := range rows {
		out[i] = NamedKey(r)
	}
	return out, nil
}
