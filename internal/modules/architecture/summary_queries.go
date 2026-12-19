package architecture

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// AppRef è un'applicazione con la sua chiave leggibile.
type AppRef struct {
	ID  string
	Key string
}

// AppImpact è una richiesta aperta che tocca l'applicazione, vista dalla scheda dell'applicazione.
type AppImpact struct {
	Key             string `json:"key"`
	Title           string `json:"title"`
	State           string `json:"state"`
	StateCategory   string `json:"state_category"`
	RequestKey      string `json:"request_key"`
	RequestTitle    string `json:"request_title"`
	RequestState    string `json:"request_state"`
	RequestCategory string `json:"request_category"`
}

// OpenImpact è un impatto aperto con l'id dell'elemento che lo porta, per controllare chi lo può leggere.
type OpenImpact struct {
	ID     string
	Impact AppImpact
}

// ApplicationsImpactedBy elenca le applicazioni degli impatti della richiesta che chi guarda può leggere
// (riservatezza compresa), non oltre 12.
func ApplicationsImpactedBy(ctx context.Context, tx pgx.Tx, requestID string) ([]AppRef, error) {
	rows, err := tx.Query(ctx, `select distinct a.id::text, a.ref
		from scope_impacts x
		join elements ie on ie.tenant_id = x.tenant_id and ie.id = x.element_id and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id))
		left join options io on io.tenant_id = ie.tenant_id and io.id = ie.state_id
		join elements a on a.tenant_id = x.tenant_id and a.id = x.application_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
		join spaces sp on sp.tenant_id = a.tenant_id and sp.id = a.space_id
		where x.request_id = $1 and coalesce(io.category, '') <> 'cancelled'
		order by 2 limit 12`, requestID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AppRef, error) {
		var a AppRef
		return a, r.Scan(&a.ID, &a.Key)
	})
}

// IsJoined dice se l'applicazione è stata riunita in un'altra.
func IsJoined(ctx context.Context, tx pgx.Tx, applicationID string) (bool, error) {
	var joined bool
	err := tx.QueryRow(ctx, "select coalesce((select joined_into is not null from ext_application where element_id = $1), false)", applicationID).Scan(&joined)
	return joined, err
}

// TeamLeadName legge il nome del referente del team (nil se non ne ha).
func TeamLeadName(ctx context.Context, tx pgx.Tx, teamID string) (*string, error) {
	var lead *string
	err := tx.QueryRow(ctx, `select m.display_name from org_units t left join members m on m.tenant_id = t.tenant_id and m.id = t.manager_id where t.id = $1`, teamID).Scan(&lead)
	return lead, err
}

// ApplicationOrigin legge l'origine dell'applicazione (interna se non è registrata).
func ApplicationOrigin(ctx context.Context, tx pgx.Tx, applicationID string) (string, error) {
	var origin string
	err := tx.QueryRow(ctx, "select coalesce((select origin from ext_application where element_id = $1), 'internal')", applicationID).Scan(&origin)
	return origin, err
}

// OpenImpactsOfApplication elenca gli impatti aperti sull'applicazione con la richiesta che li porta, non oltre 40.
func OpenImpactsOfApplication(ctx context.Context, tx pgx.Tx, applicationID string) ([]OpenImpact, error) {
	rows, err := tx.Query(ctx, `select ie.id::text, ie.ref, ie.title, coalesce(io.name, ''), coalesce(io.category, ''),
		rq.ref, rq.title, coalesce(ro.name, ''), coalesce(ro.category, '')
		from scope_impacts x
		join elements ie on ie.tenant_id = x.tenant_id and ie.id = x.element_id and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id)) and not ie.is_draft
		join spaces isp on isp.tenant_id = ie.tenant_id and isp.id = ie.space_id
		left join options io on io.tenant_id = ie.tenant_id and io.id = ie.state_id
		join elements rq on rq.tenant_id = x.tenant_id and rq.id = x.request_id and rq.deleted_at is null and (rq.confidential_root_id is null or conf_viewer_ok(rq.confidential_root_id))
		join spaces rs on rs.tenant_id = rq.tenant_id and rs.id = rq.space_id
		left join options ro on ro.tenant_id = rq.tenant_id and ro.id = rq.state_id
		where x.application_id = $1 and coalesce(io.category, '') not in ('done', 'cancelled') and coalesce(ro.category, '') not in ('done', 'cancelled')
		order by ie.created_at desc limit 40`, applicationID)
	if err != nil {
		return nil, err
	}
	var imps []OpenImpact
	for rows.Next() {
		var ir OpenImpact
		x := &ir.Impact
		if err := rows.Scan(&ir.ID, &x.Key, &x.Title, &x.State, &x.StateCategory, &x.RequestKey, &x.RequestTitle, &x.RequestState, &x.RequestCategory); err != nil {
			rows.Close()
			return nil, err
		}
		imps = append(imps, ir)
	}
	rows.Close()
	return imps, rows.Err()
}
