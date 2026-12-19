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
	left join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id`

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

// AwaitedImpact è un impatto aperto di una richiesta, ancora senza stima, con il referente da avvisare.
type AwaitedImpact struct {
	ID, Key, Application, Team string
	MemberID, Who              string
	// Nudged: il referente è già stato avvisato di recente.
	Nudged bool
}

// AwaitedImpacts legge gli impatti aperti della richiesta senza stima, con il team e il referente (quello indicato
// sull'impatto o, in mancanza, il responsabile del team). nudgeKind e nudgeEvent riconoscono l'avviso già mandato,
// valido per nudgeAgainSecs secondi.
func AwaitedImpacts(ctx context.Context, tx pgx.Tx, requestID, nudgeKind, nudgeEvent string, nudgeAgainSecs float64) ([]AwaitedImpact, error) {
	rows, err := tx.Query(ctx, `select e.id::text, e.ref, coalesce(ap.title, ''), coalesce(t.name, ''),
			coalesce(ref.id::text, tl.id::text, ''), coalesce(ref.display_name, tl.display_name, ''),
			exists (select 1 from notifications n where n.element_id = e.id and n.kind = $2 and n.payload->>'event' = $3
				and n.created_at > now() - make_interval(secs => $4))
		from delivery_impacts x
		join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null
			and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		left join elements ap on ap.tenant_id = x.tenant_id and ap.id = x.application_id
			and (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id))
		left join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
		left join members tl on tl.tenant_id = t.tenant_id and tl.id = t.manager_id and tl.status = 'active'
		left join lateral (select m.id, m.display_name from stakeholders sh
			join stakeholder_roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id and sr.key = 'team_lead'
			join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id and m.status = 'active'
			where sh.element_id = e.id order by sh.created_at limit 1) ref on true
		where x.request_id = $1 and x.estimate_effort_days is null and coalesce(o.category, '') not in ('done', 'cancelled')
		order by e.number`, requestID, nudgeKind, nudgeEvent, nudgeAgainSecs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AwaitedImpact, error) {
		var a AwaitedImpact
		err := r.Scan(&a.ID, &a.Key, &a.Application, &a.Team, &a.MemberID, &a.Who, &a.Nudged)
		return a, err
	})
}
