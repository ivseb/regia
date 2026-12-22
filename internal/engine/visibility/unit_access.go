package visibility

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/internal/elementsql"
)

// readByUnit concede la lettura a chi ha element.read sull'unità dell'elemento o su un'unità con cui
// l'elemento è condiviso e, agli interni, sugli elementi delle unità aperte. Il controllo non dipende dalla persona impostata nella
// transazione, quindi vale anche dove la RLS non restringe.
func (s *Service) readByUnit(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID string) (bool, error) {
	if actor.MemberID == "" {
		return false, nil
	}
	return elementsql.New(tx).ReadByUnit(ctx, elementsql.ReadByUnitParams{
		ElementID: elementID, Units: actor.Units["element.read"], MemberID: actor.MemberID, Reach: actor.Reach["element.read"]})
}
