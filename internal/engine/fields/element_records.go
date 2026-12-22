package fields

import (
	"regia/internal/engine/internal/fieldsql"
	"regia/internal/platform/sqlval"
)

// valueParams prepara le righe dell'indice dei valori; una lista con più di 32767 valori non entra
// nella colonna smallint dell'ordine.
func valueParams(elementID string, rows []ValueRow) ([]fieldsql.InsertElementValueParams, error) {
	params := make([]fieldsql.InsertElementValueParams, len(rows))
	for i, r := range rows {
		ord, err := sqlval.Int16(r.ord)
		if err != nil {
			return nil, err
		}
		params[i] = fieldsql.InsertElementValueParams{ElementID: elementID, FieldID: r.fieldID, Ord: ord,
			VText: r.text, VNum: r.num, VTs: r.ts, VRef: r.ref}
	}
	return params, nil
}
