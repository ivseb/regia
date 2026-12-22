package architecture

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/architecture/internal/archsql"
)

// CriticalityLabels legge le etichette scelte per i livelli di criticità (livello → etichetta).
func CriticalityLabels(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	rows, err := archsql.New(tx).CriticalityLabels(ctx)
	if err != nil {
		return nil, err
	}
	set := make(map[string]string, len(rows))
	for _, r := range rows {
		set[r.SystemValue] = r.Label
	}
	return set, nil
}

// DeleteCriticalityLabel toglie l'etichetta del livello.
func DeleteCriticalityLabel(ctx context.Context, tx pgx.Tx, value string) error {
	return archsql.New(tx).DeleteCriticalityLabel(ctx, value)
}

// SaveCriticalityLabel salva l'etichetta del livello con la sua posizione.
func SaveCriticalityLabel(ctx context.Context, tx pgx.Tx, value, label string, ordinal int) error {
	return archsql.New(tx).SaveCriticalityLabel(ctx, archsql.SaveCriticalityLabelParams{SystemValue: value, Label: label, Ordinal: int32(ordinal)})
}
