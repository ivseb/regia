-- name: LockImpact :one
select coalesce(coalesce(w.impact_id,w.restart_impact_id)=i.element_id,false)::boolean as origin,
exists(select 1 from delivery_impacts d where d.element_id=i.element_id),i.request_id::text
from ext_work_package w join project_requests pr on pr.project_id=w.project_id and pr.tenant_id=w.tenant_id and pr.carries_request_scope
join ext_impact i on i.tenant_id=pr.tenant_id and i.request_id=pr.request_id
join elements e on e.id=w.element_id and e.deleted_at is null
left join options o on o.id=e.state_id
where w.project_id=sqlc.arg(project_id) and w.element_id=sqlc.arg(package_id) and i.element_id=sqlc.arg(impact_id) and coalesce(o.category,'')<>'cancelled'
for update of w,i;

-- name: AddImpact :execrows
insert into project_impact_links(package_id,impact_id,created_by) values ($1,$2,$3) on conflict do nothing;

-- name: RemoveImpact :execrows
delete from project_impact_links where package_id=$1 and impact_id=$2;

-- name: Impacts :many
select e.id::text,e.ref::text as ref,e.title,x.technical_note,exists(select 1 from delivery_impacts d where d.element_id=x.element_id), x.request_id::text,
array(select k.package_id::text from project_impact_links k join ext_work_package w on w.element_id=k.package_id and w.tenant_id=k.tenant_id where k.impact_id=e.id and w.project_id=$1 order by 1) as packages
from project_requests pr join ext_impact x on x.request_id=pr.request_id and x.tenant_id=pr.tenant_id
join elements e on e.tenant_id=x.tenant_id and e.id=x.element_id and e.deleted_at is null
join elements r on r.id=x.request_id and r.tenant_id=x.tenant_id and r.deleted_at is null
where pr.project_id=$1 and pr.carries_request_scope and (r.confidential_root_id is null or conf_viewer_ok(r.confidential_root_id))
order by e.ref;

-- name: ImpactTotals :one
with wp as (
select w.element_id,w.impact_id,coalesce(w.estimate_cost_cents,x.estimate_cost_cents) as estimated from ext_work_package w
left join ext_impact x on x.tenant_id=w.tenant_id and x.element_id=coalesce(w.impact_id,w.restart_impact_id)
join elements e on e.id=w.element_id and e.tenant_id=w.tenant_id and e.deleted_at is null
left join options o on o.id=e.state_id where w.project_id=$1 and coalesce(o.category,'')<>'cancelled'
and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
), family as (select f.id from wp,finance_family(wp.element_id) f union select f.id from wp,finance_family(wp.impact_id) f where wp.impact_id is not null)
select (select coalesce(sum(minutes),0)::bigint from work_logs where element_id in (select id from family)) as minutes,
(select coalesce(sum(amount_base_cents),0)::bigint from cost_rollups where kind='actual' and element_id in (select id from family)) as actual,
(select sum(estimated)::bigint from wp) as estimate;
