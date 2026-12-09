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
	out, err := s.revocations(ctx, tx)
	if err != nil {
		return nil, err
	}
	more, err := s.changePoints(ctx, tx, c)
	if err != nil {
		return nil, err
	}
	return append(out, more...), nil
}

// revocations: le proposte di revoca dei modelli approvati.
func (s *Service) revocations(ctx context.Context, tx pgx.Tx) ([]governance.AgendaPoint, error) {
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

// changePoints: i punti sui change (per il CAB, alla convocazione). I change autorizzati da un modello
// standard e arrivati in produzione dall'ultima seduta: «sample_size» a sorte per un controllo a campione, gli
// altri per informazione. Le emergenze autorizzate dal CAB ristretto, finché nessuna seduta ha deciso la loro
// revisione, per la revisione a posteriori. Stanno nell'anagrafica dei rilasci (changes): il tipo del change
// non serve a questo pacchetto.
func (s *Service) changePoints(ctx context.Context, tx pgx.Tx, c governance.ComposeContext) ([]governance.AgendaPoint, error) {
	rows, err := tx.Query(ctx, `select ch.element_id::text from changes ch
		where ch.element_id is not null and ch.authorized_via = 'standard'
		  and exists (select 1 from deployments_live d join environments en on en.tenant_id = d.tenant_id and en.id = d.environment_id
		              where d.change_id = ch.id and en.is_production and d.status = 'succeeded' and ($1::timestamptz is null or d.started_at > $1))
		order by md5(ch.element_id::text || $2)`, c.Since, c.MeetingID)
	if err != nil {
		return nil, err
	}
	std, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	var out []governance.AgendaPoint
	for i, id := range std {
		purpose := governance.PurposeInfo
		if i < c.SampleSize {
			purpose = governance.PurposeSample
		}
		out = append(out, governance.AgendaPoint{ElementID: id, Purpose: purpose})
	}
	rows, err = tx.Query(ctx, `select ch.element_id::text from changes ch
		where ch.element_id is not null and ch.authorized_via = 'cab_ristretto'
		  and not exists (select 1 from meeting_items i join meetings m on m.tenant_id = i.tenant_id and m.id = i.meeting_id
		                  where i.element_id = ch.element_id and i.purpose = 'revisione_a_posteriori' and i.outcome in ('approved', 'rejected') and m.status <> 'cancelled')
		order by ch.authorized_at`)
	if err != nil {
		return nil, err
	}
	emerg, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for _, id := range emerg {
		out = append(out, governance.AgendaPoint{ElementID: id, Purpose: governance.PurposePostReview})
	}
	return out, nil
}
