package reviews

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// TypeNameByKey dà il nome del tipo di valutazione con quella chiave.
func TypeNameByKey(ctx context.Context, tx pgx.Tx, key string) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `select name from review_types where key = $1`, key).Scan(&name)
	return name, err
}

// KeyExists dice se la chiave è già usata da un modello di questionario o da un tipo di valutazione
// (le tabelle che hanno una chiave scelta dall'organizzazione).
func KeyExists(ctx context.Context, tx pgx.Tx, table, key string) (bool, error) {
	var q string
	switch table {
	case "questionnaire_templates":
		q = "select exists (select 1 from questionnaire_templates where key = $1)"
	case "review_types":
		q = "select exists (select 1 from review_types where key = $1)"
	default:
		return false, fmt.Errorf("tabella non ammessa: %s", table)
	}
	var u bool
	err := tx.QueryRow(ctx, q, key).Scan(&u)
	return u, err
}

// UnitHasMembers dice se l'unità ha almeno una persona attiva che può valutare.
func UnitHasMembers(ctx context.Context, tx pgx.Tx, unitID string) (bool, error) {
	members, err := unitMembers(ctx, tx, unitID)
	return len(members) > 0, err
}
