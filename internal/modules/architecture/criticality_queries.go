package architecture

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// CriticalityLabels legge le etichette scelte per i livelli di criticità (livello → etichetta).
func CriticalityLabels(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	rows, err := tx.Query(ctx, `select system_value, label from criticality_labels`)
	if err != nil {
		return nil, err
	}
	set := map[string]string{}
	var v, l string
	if _, err := pgx.ForEachRow(rows, []any{&v, &l}, func() error { set[v] = l; return nil }); err != nil {
		return nil, err
	}
	return set, nil
}

// DeleteCriticalityLabel toglie l'etichetta del livello.
func DeleteCriticalityLabel(ctx context.Context, tx pgx.Tx, value string) error {
	_, err := tx.Exec(ctx, `delete from criticality_labels where system_value = $1`, value)
	return err
}

// SaveCriticalityLabel salva l'etichetta del livello con la sua posizione.
func SaveCriticalityLabel(ctx context.Context, tx pgx.Tx, value, label string, ordinal int) error {
	_, err := tx.Exec(ctx, `insert into criticality_labels (tenant_id, system_value, label, ordinal) values (app_tenant(), $1, $2, $3)
				on conflict (tenant_id, system_value) do update set label = excluded.label, ordinal = excluded.ordinal`, value, label, ordinal)
	return err
}
