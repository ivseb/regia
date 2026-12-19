package engine

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// readByUnit concede la lettura a chi ha element.read su un'unità: l'elemento sta nel suo
// perimetro o in un'unità aperta. Il controllo non dipende dalla persona impostata nella
// transazione, quindi vale anche dove la RLS non restringe.
func (s *Service) readByUnit(ctx context.Context, tx pgx.Tx, actor Actor, elementID string) (bool, error) {
	units := actor.Units["element.read"]
	if len(units) == 0 {
		return false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from elements e where e.id = $1
		and (e.unit_id = any($2::uuid[]) or e.unit_id in (select id from org_units where visibility = 'open')))`,
		elementID, units).Scan(&ok)
	return ok, err
}
