package governance

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// BodyRole è un organo in cui il membro siede, con il suo posto più alto (chair, secretary, member).
type BodyRole struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

// BodiesOfMember elenca gli organi attivi in cui il membro siede (anche tramite un gruppo), con il posto
// più alto, dal presidente al membro e poi per nome.
func BodiesOfMember(ctx context.Context, tx pgx.Tx, memberID string) ([]BodyRole, error) {
	rows, err := tx.Query(ctx, `select b.id::text, b.name,
		       case when b.chair_id = $1 then 'chair' when b.secretary_id = $1 then 'secretary' else 'member' end
		from governance_bodies b
		where not b.archived and (b.chair_id = $1 or b.secretary_id = $1
		   or exists (select 1 from governance_body_members bm where bm.tenant_id = b.tenant_id and bm.body_id = b.id and bm.member_id = $1)
		   or exists (select 1 from governance_body_groups bg where bg.tenant_id = b.tenant_id and bg.body_id = b.id and bg.group_id in (select member_groups($1))))
		order by case when b.chair_id = $1 then 0 when b.secretary_id = $1 then 1 else 2 end, b.name`, memberID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[BodyRole])
	if out == nil {
		out = []BodyRole{}
	}
	return out, err
}
