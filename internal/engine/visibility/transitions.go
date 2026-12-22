package visibility

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/visibilitysql"
)

// HasRole dice se il membro ha uno dei ruoli stakeholder indicati sull'elemento.
func HasRole(ctx context.Context, tx pgx.Tx, elementID, memberID string, roles []string) (bool, error) {
	if memberID == "" {
		return false, nil
	}
	return visibilitysql.New(tx).HasRole(ctx, visibilitysql.HasRoleParams{
		ElementID: elementID, MemberID: memberID, Roles: roles,
	})
}
