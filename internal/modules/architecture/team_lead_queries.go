package architecture

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// LeadsTeam dice se il membro è il referente di almeno un team.
func LeadsTeam(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	var leads bool
	err := tx.QueryRow(ctx, `select exists (select 1 from org_units where kind = 'team' and manager_id = $1)`, memberID).Scan(&leads)
	return leads, err
}
