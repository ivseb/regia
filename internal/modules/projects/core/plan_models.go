package core

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/projects/internal/itemssql"
)

// ValidTemplate dice se il modello esiste: di sistema o dell'organizzazione e non archiviato.
func ValidTemplate(ctx context.Context, tx pgx.Tx, key string) (bool, error) {
	if slices.Contains(Templates, key) {
		return true, nil
	}
	return itemssql.New(tx).HasTemplate(ctx, key)
}
