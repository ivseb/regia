package reviews

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/sqlval"
)

// RolesChanged: è cambiato chi ha un ruolo sul progetto. Le valutazioni nate quando quel ruolo mancava sono in mano a
// chi le ha aperte, spesso chi ha firmato per ultimo la richiesta: passano a chi le deve compilare, se nessuno le ha iniziate.
func (s *Service) RolesChanged(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) error {
	q := reviewsql.New(tx)
	rows, err := q.FallbackOwnedReviews(ctx, reviewsql.FallbackOwnedReviewsParams{OwnerRole: RoleOwner, ProjectID: projectID})
	if err != nil {
		return err
	}
	for _, r := range rows {
		owners, err := ownersFor(ctx, tx, r.OwnerRoles, r.WorkPackageID, projectID)
		if err != nil {
			return err
		}
		keep := slices.ContainsFunc(owners, func(h holder) bool { return sqlval.Deref(h.member) == r.OpenerID })
		if len(owners) == 0 || keep {
			continue
		}
		if err := q.RemoveMemberRole(ctx, reviewsql.RemoveMemberRoleParams{Role: RoleOwner, ElementID: r.ReviewID, MemberID: r.OpenerID}); err != nil {
			return err
		}
		for _, h := range owners {
			// Assegna e avvisa: da ora la valutazione è fra le cose da fare di questa persona.
			if err := engine.SetStakeholder(ctx, tx, actor, r.ReviewID, RoleOwner, sqlval.Deref(h.member), sqlval.Deref(h.group), false); err != nil {
				return err
			}
		}
	}
	return nil
}
