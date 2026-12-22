package engine

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/fieldsql"
)

// Tag è un'etichetta (tag) di un elemento, in forma compatta per le liste.
type Tag struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color,omitempty"`
}

// TagsOf dà le etichette degli elementi indicati con una sola query aggregata (nessun N+1): quelle
// condivise del tenant e le personali di chi guarda. Le righe di element_tags si leggono dalla
// chiave primaria (tenant, elemento, etichetta), quindi il costo segue la pagina e non lo spazio.
func TagsOf(ctx context.Context, tx pgx.Tx, memberID string, ids []string) (map[string][]Tag, error) {
	out := map[string][]Tag{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := fieldsql.New(tx).ElementTagRows(ctx, fieldsql.ElementTagRowsParams{Ids: ids, MemberID: memberID})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ElementID] = append(out[r.ElementID], Tag{ID: r.TagID, Name: r.Name, Color: r.Color})
	}
	return out, nil
}

// AttachTags completa le etichette degli elementi di una pagina di risultati.
func AttachTags(ctx context.Context, tx pgx.Tx, memberID string, items []*Element) error {
	ids := make([]string, len(items))
	for i, el := range items {
		ids[i] = el.ID
	}
	m, err := TagsOf(ctx, tx, memberID, ids)
	if err != nil {
		return err
	}
	for _, el := range items {
		el.Tags = m[el.ID]
	}
	return nil
}
