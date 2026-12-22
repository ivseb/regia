package architecture

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/architecture/internal/archsql"
)

// LeadsTeam dice se il membro è il referente di almeno un team.
func LeadsTeam(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	return archsql.New(tx).LeadsTeam(ctx, memberID)
}
