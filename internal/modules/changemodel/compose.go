package changemodel

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/governance"
)

// composeAgenda: i punti che dipendono dai modelli. Per il CAB, alla convocazione, le proposte di revoca
// dei modelli approvati. L'approvazione di un modello nuovo non serve qui: è un passo dell'organo e la
// iscrive l'ordine del giorno automatico.
func (s *Service) composeAgenda(ctx context.Context, tx pgx.Tx, actor engine.Actor, c governance.ComposeContext) ([]governance.AgendaPoint, error) {
	if c.BodyKind != "cab" {
		return nil, nil
	}
	if err := s.ExpireDue(ctx, tx, actor); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select e.id::text from ext_change_model x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
		join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where e.deleted_at is null and o.category = 'done' and x.revoke_proposed_at is not null order by x.revoke_proposed_at`)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := make([]governance.AgendaPoint, 0, len(ids))
	for _, id := range ids {
		out = append(out, governance.AgendaPoint{ElementID: id, Purpose: governance.PurposeRevoke})
	}
	return out, nil
}
