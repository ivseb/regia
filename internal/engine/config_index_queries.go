package engine

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/controlsql"
)

// FieldKeyName è un oggetto di configurazione con la sua chiave e il nome leggibile.
type FieldKeyName struct {
	Key, Name string
}

// CustomFieldNames elenca i campi che non sono di sistema, per nome.
func CustomFieldNames(ctx context.Context, tx pgx.Tx) ([]FieldKeyName, error) {
	rows, err := controlsql.New(tx).CustomFieldNames(ctx)
	if err != nil {
		return nil, err
	}
	var out []FieldKeyName
	for _, r := range rows {
		out = append(out, FieldKeyName{Key: r.Key, Name: r.Name})
	}
	return out, nil
}

// ConfigOwnerLabels dà i nomi dei responsabili di un oggetto o di tutta l'area (incarichi di gestore), senza voci vuote.
func ConfigOwnerLabels(ctx context.Context, tx pgx.Tx, area, kind, key string) ([]string, error) {
	names, err := controlsql.New(tx).ConfigOwnerLabels(ctx, controlsql.ConfigOwnerLabelsParams{Area: area, Kind: kind, Key: key})
	if err != nil {
		return nil, err
	}
	names = slices.DeleteFunc(names, func(n string) bool { return strings.TrimSpace(n) == "" })
	if names == nil {
		names = []string{}
	}
	return names, nil
}
