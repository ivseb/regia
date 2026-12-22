package architecture

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/architecture/internal/archsql"
)

// TeamHead è un team con il nome e, se c'è, il suo responsabile.
type TeamHead struct {
	ID, Name string
	LeadID   *string
}

// TeamByID legge il team con quell'identificativo; pgx.ErrNoRows se non esiste.
func TeamByID(ctx context.Context, tx pgx.Tx, id string) (TeamHead, error) {
	t, err := archsql.New(tx).TeamByID(ctx, id)
	return TeamHead{ID: t.ID, Name: t.Name, LeadID: t.ManagerID}, err
}
