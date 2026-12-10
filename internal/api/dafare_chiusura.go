package api

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report"
)

// «Il richiedente chiede di chiuderla» (verifica di usabilità, C16): la richiesta di chiusura
// (report/portal_chiusura.go) diventa una voce delle richieste del demand manager, con il motivo e i pulsanti
// per chiuderla o per rispondere. Se nessuno ha il ruolo, la voce arriva all'amministratore. Sparisce
// quando la richiesta è decisa. Step è il passaggio che la chiude, se da questa fase c'è.
func (s *Server) todoCloseAsks(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	admin := engine.ActsAsAdmin(actor)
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
		order by c.created_at limit 100`, actor.MemberID, admin)
	if err != nil {
		return nil, err
	}
	type row struct {
		id, elID, key, title, state, by, reason string
		at                                      time.Time
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		return x, r.Scan(&x.id, &x.elID, &x.key, &x.title, &x.state, &x.by, &x.reason, &x.at)
	})
	if err != nil {
		return nil, err
	}
	var out []todoItem
	for _, x := range list {
		since := x.at
		it := todoItem{Kind: "close_asked", ID: x.id, Key: x.key, Title: x.title, State: x.state, By: x.by, Note: x.reason, Since: &since}
		// Il passaggio che la chiude, se da questa fase c'è (il motivo del richiedente lo scrive il server).
		if el, err := s.eng.Get(ctx, tx, actor, x.elID); err == nil {
			trs, err := s.eng.Available(ctx, tx, actor, el)
			if err != nil {
				return nil, err
			}
			if t, ok, err := report.CloseTarget(ctx, tx, el, trs); err != nil {
				return nil, err
			} else if ok {
				it.Step = stepOf(&engine.AdvanceStep{TransitionView: t})
			}
		} else if forbiddenIsEmpty(err) != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, nil
}
