package todo

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// CancelledProjectCandidate è una richiesta del membro il cui progetto è stato annullato.
type CancelledProjectCandidate struct{ ID, ProjectID, ProjectKey, ProjectTitle string }

// CancelledProjectCandidates legge le richieste del membro collegate a un progetto annullato, le più
// ferme per prime.
func CancelledProjectCandidates(ctx context.Context, tx pgx.Tx, memberID string) ([]CancelledProjectCandidate, error) {
	rows, err := tx.Query(ctx, `select e.id::text, p.id::text, coalesce(p.ref, ''), p.title
		from elements e
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
		join project_requests pr on pr.tenant_id = e.tenant_id and pr.request_id = e.id
		join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id and p.deleted_at is null
		     and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
		join options po on po.tenant_id = p.tenant_id and po.id = p.state_id and po.category = 'cancelled'
		where `+RequestMine+`
		order by e.updated_at limit 50`, memberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (CancelledProjectCandidate, error) {
		var x CancelledProjectCandidate
		return x, r.Scan(&x.ID, &x.ProjectID, &x.ProjectKey, &x.ProjectTitle)
	})
}
