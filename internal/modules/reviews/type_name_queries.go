package reviews

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/reviews/internal/reviewsql"
)

// TypeNameByKey dà il nome del tipo di valutazione con quella chiave.
func TypeNameByKey(ctx context.Context, tx pgx.Tx, key string) (string, error) {
	return reviewsql.New(tx).ReviewTypeName(ctx, key)
}

// KeyExists dice se la chiave è già usata da un modello di questionario o da un tipo di valutazione
// (le tabelle che hanno una chiave scelta dall'organizzazione).
func KeyExists(ctx context.Context, tx pgx.Tx, table, key string) (bool, error) {
	switch table {
	case "questionnaire_templates":
		return reviewsql.New(tx).TemplateKeyExists(ctx, key)
	case "review_types":
		return reviewsql.New(tx).ReviewTypeKeyExists(ctx, key)
	}
	return false, fmt.Errorf("tabella non ammessa: %s", table)
}

// UnitHasMembers dice se l'unità ha almeno una persona attiva che può valutare.
func UnitHasMembers(ctx context.Context, tx pgx.Tx, unitID string) (bool, error) {
	members, err := unitMembers(ctx, tx, unitID)
	return len(members) > 0, err
}
