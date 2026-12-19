package architecture

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// TeamHead è un team con il nome e, se c'è, il suo responsabile.
type TeamHead struct {
	ID, Name string
	LeadID   *string
}

// TeamByID legge il team con quell'identificativo; pgx.ErrNoRows se non esiste.
func TeamByID(ctx context.Context, tx pgx.Tx, id string) (TeamHead, error) {
	var t TeamHead
	err := tx.QueryRow(ctx, "select id::text, name, manager_id::text from org_units where kind = 'team' and id::text = $1", id).Scan(&t.ID, &t.Name, &t.LeadID)
	return t, err
}
