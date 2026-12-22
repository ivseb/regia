package providers

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/risk/internal/risksql"
)

// RoleHolders elenca membri e gruppi che hanno uno dei ruoli sull'elemento.
func RoleHolders(ctx context.Context, tx pgx.Tx, elementID string, roles ...string) (members, groups []string, err error) {
	rows, err := risksql.New(tx).ElementRoleHolders(ctx, risksql.ElementRoleHoldersParams{ElementID: elementID, Roles: roles})
	if err != nil {
		return nil, nil, err
	}
	for _, r := range rows {
		if r.MemberID != "" {
			members = append(members, r.MemberID)
		}
		if r.GroupID != "" {
			groups = append(groups, r.GroupID)
		}
	}
	return members, groups, nil
}
