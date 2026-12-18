package reviews

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
)

// TypeNameByKey dà il nome del tipo di valutazione con quella chiave.
func TypeNameByKey(ctx context.Context, tx pgx.Tx, key string) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `select name from review_types where key = $1`, key).Scan(&name)
	return name, err
}

// KeyExists dice se la chiave è già usata da un team valutatore, da un modello di questionario o da un tipo
// di valutazione (le tre tabelle che hanno una chiave scelta dall'organizzazione).
func KeyExists(ctx context.Context, tx pgx.Tx, table, key string) (bool, error) {
	var q string
	switch table {
	case "review_teams":
		q = "select exists (select 1 from review_teams where key = $1)"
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

// CreateEmptyGroup crea un gruppo senza membri con quel nome (poi lo si riempie da «Persone»).
func CreateEmptyGroup(ctx context.Context, tx pgx.Tx, name string) error {
	_, err := tx.Exec(ctx, "insert into groups (tenant_id, id, name) values (app_tenant(), $1, $2)", db.NewID(), name)
	return err
}
