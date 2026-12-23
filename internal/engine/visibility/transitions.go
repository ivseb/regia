package visibility

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/visibilitysql"
)

// HasRole dice se la persona ha sull'elemento uno dei ruoli indicati.
func HasRole(ctx context.Context, tx pgx.Tx, elementID, memberID string, roles []string) (bool, error) {
	ids, err := HasRoleAmong(ctx, tx, []string{elementID}, memberID, roles)
	return len(ids) > 0, err
}

// HasRoleAmong restituisce gli elementi dell'elenco su cui la persona ha uno dei ruoli indicati.
func HasRoleAmong(ctx context.Context, tx pgx.Tx, elementIDs []string, memberID string, roles []string) ([]string, error) {
	if memberID == "" || len(elementIDs) == 0 {
		return nil, nil
	}
	return visibilitysql.New(tx).HasRoleAmong(ctx, visibilitysql.HasRoleAmongParams{Ids: elementIDs, MemberID: memberID, Roles: roles})
}
