package projects

import (
	"context"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/platform/audit"
)

type TraceLink struct {
	Package string `json:"package"`
	Impact  string `json:"impact"`
	Remove  bool   `json:"remove"`
}
type TraceImpact struct {
	ID       string   `json:"id"`
	Key      string   `json:"key"`
	Title    string   `json:"title"`
	Note     string   `json:"note"`
	Included bool     `json:"included"`
	Packages []string `json:"packages"`
}
type ProjectTrace struct {
	Actual   int64         `json:"actual"`
	Estimate *int64        `json:"estimate"`
	Currency string        `json:"currency"`
	Items    []TraceImpact `json:"items"`
	Minutes  int64         `json:"minutes"`
}

// I collegamenti supplementari non trasferiscono costi e non cambiano l'origine.
// Le ore si contano sull'unione delle famiglie di lavoro, prima di ogni collegamento.
func (s *Service) ImpactLinks(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in *TraceLink) (*ProjectTrace, error) {
	p, err := s.project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := canPlan(ctx, tx, actor, p.ID); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	if in != nil {
		if !engine.IsUUID(in.Package) || !engine.IsUUID(in.Impact) {
			return nil, engine.ErrNotFound
		}
		var origin, live bool
		var request string
		err = tx.QueryRow(ctx, `select coalesce(coalesce(w.impact_id,w.restart_impact_id)=i.element_id,false),
   exists(select 1 from delivery_impacts d where d.element_id=i.element_id),i.request_id::text
   from ext_work_package w join project_requests pr on pr.project_id=w.project_id and pr.tenant_id=w.tenant_id
   join ext_impact i on i.tenant_id=pr.tenant_id and i.request_id=pr.request_id
   join elements e on e.id=w.element_id and e.deleted_at is null
   left join options o on o.id=e.state_id
   where w.project_id=$1 and w.element_id=$2 and i.element_id=$3 and coalesce(o.category,'')<>'cancelled'
   for update of w,i`, p.ID, in.Package, in.Impact).Scan(&origin, &live, &request)
		if err == pgx.ErrNoRows {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		for _, id := range []string{request, in.Package, in.Impact} {
			if ok, er := s.eng.CanRead(ctx, tx, actor, id); er != nil {
				return nil, er
			} else if !ok {
				return nil, engine.ErrNotFound
			}
		}
		if origin || (!live && !in.Remove) || p.StateCategory == "cancelled" || p.StateCategory == "done" {
			return nil, engine.ErrConflict
		}
		sql := `insert into project_impact_links(package_id,impact_id,created_by) values ($1,$2,$3) on conflict do nothing`
		params := []any{in.Package, in.Impact, actor.MemberID}
		if in.Remove {
			sql = `delete from project_impact_links where package_id=$1 and impact_id=$2`
			params = params[:2]
		}
		tag, err := tx.Exec(ctx, sql, params...)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() > 0 {
			if err := audit.Append(ctx, tx, audit.Event{Action: "project.impact_link", EntityType: "project", EntityID: p.ID, ActorMemberID: actor.MemberID, ActorAccountID: actor.AccountID, IP: actor.IP, Payload: map[string]any{"impact": in.Impact, "package": in.Package, "removed": in.Remove}}); err != nil {
				return nil, err
			}
		}
	}
	rows, err := tx.Query(ctx, `select e.id::text,e.ref,e.title,x.technical_note,exists(select 1 from delivery_impacts d where d.element_id=x.element_id), x.request_id::text,
 array(select k.package_id::text from project_impact_links k join ext_work_package w on w.element_id=k.package_id and w.tenant_id=k.tenant_id where k.impact_id=e.id and w.project_id=$1 order by 1)
 from project_requests pr join ext_impact x on x.request_id=pr.request_id and x.tenant_id=pr.tenant_id
 join elements e on e.tenant_id=x.tenant_id and e.id=x.element_id and e.deleted_at is null
 join elements r on r.id=x.request_id and r.tenant_id=x.tenant_id and r.deleted_at is null
 where pr.project_id=$1 and (r.confidential_root_id is null or conf_viewer_ok(r.confidential_root_id))
 order by e.ref`, p.ID)
	if err != nil {
		return nil, err
	}
	type item struct {
		TraceImpact
		request string
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (item, error) {
		var a item
		err := row.Scan(&a.ID, &a.Key, &a.Title, &a.Note, &a.Included, &a.request, &a.Packages)
		return a, err
	})
	if err != nil {
		return nil, err
	}
	out := &ProjectTrace{Items: []TraceImpact{}}
	seen := map[string]bool{}
	readable := func(id string) (bool, error) {
		if ok, exists := seen[id]; exists {
			return ok, nil
		}
		ok, err := s.eng.CanRead(ctx, tx, actor, id)
		seen[id] = ok
		return ok, err
	}
	for _, a := range all {
		if ok, err := readable(a.request); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		if ok, err := readable(a.ID); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		visible := []string{}
		for _, id := range a.Packages {
			if ok, err := readable(id); err != nil {
				return nil, err
			} else if ok {
				visible = append(visible, id)
			}
		}
		a.Packages = visible
		out.Items = append(out.Items, a.TraceImpact)
	}
	st, err := finance.GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	out.Currency = st.BaseCurrency
	err = tx.QueryRow(ctx, `with wp as (
 select w.element_id,w.impact_id,coalesce(w.estimate_cost_cents,x.estimate_cost_cents) as estimated from ext_work_package w
 left join ext_impact x on x.tenant_id=w.tenant_id and x.element_id=coalesce(w.impact_id,w.restart_impact_id)
 join elements e on e.id=w.element_id and e.tenant_id=w.tenant_id and e.deleted_at is null
 left join options o on o.id=e.state_id where w.project_id=$1 and coalesce(o.category,'')<>'cancelled'
 and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
 ), family as (select f.id from wp,finance_family(wp.element_id) f union select f.id from wp,finance_family(wp.impact_id) f where wp.impact_id is not null)
 select (select coalesce(sum(minutes),0)::bigint from work_logs where element_id in (select id from family)),
 (select coalesce(sum(amount_base_cents),0)::bigint from cost_rollups where kind='actual' and element_id in (select id from family)),
 (select sum(estimated)::bigint from wp)`, p.ID).Scan(&out.Minutes, &out.Actual, &out.Estimate)
	return out, err
}
