package config

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/elementsql"

	"regia/internal/platform/sqlval"
)

// AddActivity scrive una voce nella storia dell'elemento (es. decisioni di approvazione).
func AddActivity(ctx context.Context, tx pgx.Tx, elementID, actorID, kind, field string, added, removed any) error {
	return elementsql.New(tx).InsertActivity(ctx, elementsql.InsertActivityParams{
		ElementID: elementID, ActorID: sqlval.OptionalString(actorID), Kind: kind, FieldKey: sqlval.OptionalString(field),
		Added: JsonBytes(added), Removed: JsonBytes(removed)})
}

// JsonBytes prepara un valore per le colonne jsonb della storia. I valori semplici (testi,
// numeri, elenchi dei campi personalizzati) si codificano qui: pgx passerebbe un testo Go
// così com'è, come JSON già scritto.
func JsonBytes(v any) []byte {
	switch x := v.(type) {
	case nil:
		return nil
	case []byte:
		return x
	case json.RawMessage:
		return x
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}
