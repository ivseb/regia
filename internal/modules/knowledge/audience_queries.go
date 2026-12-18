package knowledge

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// AudienceOption è un gruppo o un ruolo da scegliere come pubblico di una campagna di lettura.
type AudienceOption struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Members int    `json:"members,omitempty"`
}

// AudienceGroups elenca i gruppi con il numero di persone effettive.
func AudienceGroups(ctx context.Context, tx pgx.Tx) ([]AudienceOption, error) {
	rows, err := tx.Query(ctx, `select g.id::text, g.name, (select count(*) from group_effective_members(g.id))::int
			from groups g order by g.name limit 500`)
	if err != nil {
		return nil, err
	}
	groups, err := pgx.CollectRows(rows, pgx.RowToStructByPos[AudienceOption])
	if groups == nil {
		groups = []AudienceOption{}
	}
	return groups, err
}

// AudienceRoles elenca i ruoli.
func AudienceRoles(ctx context.Context, tx pgx.Tx) ([]AudienceOption, error) {
	rows, err := tx.Query(ctx, `select r.id::text, r.name from roles r order by r.name limit 200`)
	if err != nil {
		return nil, err
	}
	roles := []AudienceOption{}
	for rows.Next() {
		var o AudienceOption
		if err := rows.Scan(&o.ID, &o.Name); err != nil {
			rows.Close()
			return nil, err
		}
		roles = append(roles, o)
	}
	rows.Close()
	return roles, rows.Err()
}
