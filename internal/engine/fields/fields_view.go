package fields

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/internal/fieldsql"
)

// Viste dei campi personalizzati per il dettaglio e per i form, e fatti delle condizioni.

// OptionView è un'opzione di un insieme di valori. Color è un token del tema
// (accent, ok, flag, danger, muted, fg) o vuoto: l'interfaccia lo rende con le variabili
// del tema scelto, mai con un colore fisso.
type OptionView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color,omitempty"`
	Archived bool   `json:"archived,omitempty"`
	// Labels: nome per lingua (solo visualizzazione; il valore resta Name).
	Labels map[string]string `json:"labels,omitempty"`
}

// RefLabel è l'etichetta di un riferimento (persona, gruppo, elemento).
type RefLabel struct {
	Label string `json:"label"`
	Key   string `json:"key,omitempty"`  // elementi: DEM-12
	Type  string `json:"type,omitempty"` // elementi: chiave del tipo
}

// OptionsOf legge le opzioni (anche archiviate) degli insiemi indicati.
func OptionsOf(ctx context.Context, tx pgx.Tx, setIDs []string) (map[string][]OptionView, error) {
	out := map[string][]OptionView{}
	if len(setIDs) == 0 {
		return out, nil
	}
	rows, err := fieldsql.New(tx).OptionsOfSets(ctx, setIDs)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.OptionSetID] = append(out[r.OptionSetID], OptionView{ID: r.ID, Name: r.Name, Color: r.Color,
			Archived: r.Archived, Labels: core.ParseLabels(r.Labels)})
	}
	return out, nil
}

// StringsOf legge un valore di campo come elenco di testi: un testo solo, o un elenco.
func StringsOf(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
