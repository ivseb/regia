package demand

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// PathImpact è un impatto mostrato nel percorso della richiesta.
type PathImpact struct {
	Key           string `json:"key"`
	Title         string `json:"title"`
	Application   string `json:"application"`
	Team          string `json:"team"`
	State         string `json:"state"`
	StateCategory string `json:"state_category"`
	Current       bool   `json:"current,omitempty"`
}

const pathImpactsSelect = `select e.id::text, e.ref, e.title, coalesce(ap.title, ''), coalesce(t.name, ''), coalesce(o.name, ''), coalesce(o.category, '')
	from delivery_impacts x
	join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
	left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
	left join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
	left join teams t on t.tenant_id = x.tenant_id and t.id = x.team_id`

// PathImpacts elenca gli impatti per team: per una richiesta tutti quelli non annullati, nell'ordine di priorità
// delle aree se è stato dato; per un impatto, lui solo. Current segna l'elemento da cui si guarda.
func PathImpacts(ctx context.Context, tx pgx.Tx, elementID string, isRequest bool) ([]PathImpact, error) {
	q := pathImpactsSelect
	if isRequest {
		q += ` where x.request_id = $1 and coalesce(o.category, '') <> 'cancelled' order by impact_priority(x.element_id) nulls last, e.number`
	} else {
		q += ` where x.element_id = $1`
	}
	rows, err := tx.Query(ctx, q, elementID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PathImpact, error) {
		var id string
		var v PathImpact
		err := r.Scan(&id, &v.Key, &v.Title, &v.Application, &v.Team, &v.State, &v.StateCategory)
		v.Current = id == elementID
		return v, err
	})
}
