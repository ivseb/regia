package core

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/work/internal/timesql"
)

// CreateType è un tipo che si può creare in uno spazio: l'interfaccia lo propone nel dialogo
// «Nuovo elemento» con i campi che gli sono associati.
type CreateType struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Color   string   `json:"color,omitempty"`
	Parents []string `json:"parents"` // tipi ammessi come genitore
	Points  bool     `json:"points"`  // ha il campo «punti» tra quelli associati
}

// CreateTypesOf: i tipi indicati (nell'ordine dato) con nome, genitori ammessi e se hanno i punti.
// I nomi nella lingua dell'utente li risolve l'interfaccia (useTypeNames).
func CreateTypesOf(ctx context.Context, tx pgx.Tx, keys []string) ([]CreateType, error) {
	out := []CreateType{}
	if len(keys) == 0 {
		return out, nil
	}
	rows, err := timesql.New(tx).CreateTypes(ctx, timesql.CreateTypesParams{PointsField: FieldPoints, Keys: keys})
	if err != nil {
		return nil, err
	}
	byKey := map[string]CreateType{}
	for _, r := range rows {
		c := CreateType{Key: r.Key, Name: r.Name, Color: r.Color, Points: r.Points, Parents: ParentTypesOf(r.Key)}
		if c.Parents == nil {
			c.Parents = []string{}
		}
		byKey[c.Key] = c
	}
	for _, k := range keys {
		if t, ok := byKey[k]; ok {
			out = append(out, t)
		}
	}
	return out, nil
}
