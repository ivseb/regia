package plan

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/internal/suppliersql"
)

// FollowsAPart: l'attore segue almeno una parte aperta del progetto (un ruolo che pianifica la parte).
func FollowsAPart(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) (bool, error) {
	roles, err := engine.RolesWith(ctx, tx, engine.CapPlansPart)
	if err != nil || len(roles) == 0 {
		return false, err
	}
	return suppliersql.New(tx).FollowsPart(ctx, suppliersql.FollowsPartParams{ProjectID: projectID, MemberID: actor.MemberID, Roles: roles})
}
