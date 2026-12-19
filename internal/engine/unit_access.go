package engine

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// readByUnit concede la lettura a chi ha element.read sull'unità dell'elemento o su un'unità con cui
// l'elemento è condiviso e, agli interni, sugli elementi delle unità aperte. Il controllo non dipende dalla persona impostata nella
// transazione, quindi vale anche dove la RLS non restringe.
func (s *Service) readByUnit(ctx context.Context, tx pgx.Tx, actor Actor, elementID string) (bool, error) {
	if actor.MemberID == "" {
		return false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from elements e where e.id = $1
		and (e.unit_id = any($2::uuid[]) or e.shared_read && $4::uuid[]
		  or (e.unit_id in (select id from org_units where visibility = 'open') and member_internal($3::uuid))))`,
		elementID, actor.Units["element.read"], actor.MemberID, actor.Reach["element.read"]).Scan(&ok)
	return ok, err
}
