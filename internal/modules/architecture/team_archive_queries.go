package architecture

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/architecture/internal/archsql"
)

// ArchivedTeam è un team archiviato.
type ArchivedTeam struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ArchivedTeams elenca i team archiviati per nome.
func ArchivedTeams(ctx context.Context, tx pgx.Tx) ([]ArchivedTeam, error) {
	rows, err := archsql.New(tx).ArchivedTeams(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ArchivedTeam, len(rows))
	for i, r := range rows {
		out[i] = ArchivedTeam(r)
	}
	return out, nil
}

// LockTeam legge e blocca il team; se non c'è torna pgx.ErrNoRows.
func LockTeam(ctx context.Context, tx pgx.Tx, id string) (name string, archived bool, err error) {
	t, err := archsql.New(tx).LockTeam(ctx, id)
	return t.Name, t.Archived, err
}

// ApplicationsOwnedByTeam conta le applicazioni non eliminate di cui il team è proprietario.
func ApplicationsOwnedByTeam(ctx context.Context, tx pgx.Tx, teamID string) (int, error) {
	apps, err := archsql.New(tx).ApplicationsOwnedByTeam(ctx, teamID)
	return int(apps), err
}

// SetTeamArchived archivia o ripristina il team.
func SetTeamArchived(ctx context.Context, tx pgx.Tx, id string, archived bool) error {
	return archsql.New(tx).SetTeamArchived(ctx, archsql.SetTeamArchivedParams{ID: id, Archived: archived})
}
