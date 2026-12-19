package architecture

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ArchivedTeam è un team archiviato.
type ArchivedTeam struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ArchivedTeams elenca i team archiviati per nome.
func ArchivedTeams(ctx context.Context, tx pgx.Tx) ([]ArchivedTeam, error) {
	rows, err := tx.Query(ctx, `select id::text, name from org_units where kind = 'team' and archived order by lower(name)`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ArchivedTeam])
}

// LockTeam legge e blocca il team; se non c'è torna pgx.ErrNoRows.
func LockTeam(ctx context.Context, tx pgx.Tx, id string) (name string, archived bool, err error) {
	err = tx.QueryRow(ctx, `select name, archived from org_units where kind = 'team' and id = $1 for update`, id).Scan(&name, &archived)
	return name, archived, err
}

// ApplicationsOwnedByTeam conta le applicazioni non eliminate di cui il team è proprietario.
func ApplicationsOwnedByTeam(ctx context.Context, tx pgx.Tx, teamID string) (int, error) {
	var apps int
	err := tx.QueryRow(ctx, `select count(*) from ext_application a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
				where a.owner_team_id = $1 and e.deleted_at is null`, teamID).Scan(&apps)
	return apps, err
}

// SetTeamArchived archivia o ripristina il team.
func SetTeamArchived(ctx context.Context, tx pgx.Tx, id string, archived bool) error {
	_, err := tx.Exec(ctx, `update org_units set archived = $2 where kind = 'team' and id = $1`, id, archived)
	return err
}
