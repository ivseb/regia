package todo

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// ClosureAsk è la richiesta di chiusura di un richiedente ancora senza risposta.
type ClosureAsk struct {
	ID, ElementID, Key, Title, State, By, Reason string
	At                                           time.Time
}

// ClosureAsks legge le richieste di chiusura senza risposta delle richieste in cui il membro è demand manager;
// con asAdmin anche quelle delle richieste senza nessun demand manager.
func ClosureAsks(ctx context.Context, tx pgx.Tx, memberID string, asAdmin bool) ([]ClosureAsk, error) {
	rows, err := tx.Query(ctx, `
		select c.id::text, e.id::text, coalesce(e.ref, ''), e.title, coalesce(o.name, ''), coalesce(m.display_name, ''), c.reason, c.created_at
		from request_closures c
		join elements e on e.tenant_id = c.tenant_id and e.id = c.element_id and e.deleted_at is null and e.resolved_at is null
		     and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		left join members m on m.tenant_id = c.tenant_id and m.id = c.requested_by
		where c.answered_at is null
		  and (exists (select 1 from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'demand_manager'
		               where sh.element_id = e.id and (sh.member_id = $1 or sh.group_id in (select member_groups($1))))
		       or ($2 and not exists (select 1 from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'demand_manager'
		               where sh.element_id = e.id)))
		order by c.created_at limit 100`, memberID, asAdmin)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ClosureAsk, error) {
		var x ClosureAsk
		return x, r.Scan(&x.ID, &x.ElementID, &x.Key, &x.Title, &x.State, &x.By, &x.Reason, &x.At)
	})
}
