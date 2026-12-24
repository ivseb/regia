-- name: LinkedProjects :many
select project_id from project_requests where request_id = $1 order by created_at;

-- name: LinkedRequests :many
select request_id from project_requests where project_id = $1 order by created_at;

-- name: PlannedCost :one
select case when count(c) = count(*) then sum(c)::bigint end as cents from (
select coalesce(w.estimate_cost_cents, x.estimate_cost_cents) c from ext_work_package w
join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join ext_impact x on x.tenant_id = w.tenant_id and x.element_id = coalesce(w.impact_id, w.restart_impact_id)
where w.project_id = $1 and coalesce(o.category, '') <> 'cancelled'
union all
select x.estimate_cost_cents from delivery_impacts x
join project_requests pr on pr.tenant_id = x.tenant_id and pr.request_id = x.request_id and pr.project_id = $1 and pr.carries_request_scope
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where coalesce(o.category, '') <> 'cancelled' and not exists (select 1 from ext_work_package w
    join elements we on we.tenant_id = w.tenant_id and we.id = w.element_id and we.deleted_at is null
    where w.project_id = $1 and coalesce(w.impact_id, w.restart_impact_id) = x.element_id)) s;

-- name: ExistingProjects :many
select pr.project_id from project_requests pr
join elements e on e.tenant_id = pr.tenant_id and e.id = pr.project_id and e.deleted_at is null
where pr.request_id = $1;

-- name: HasActiveProject :one
select exists (select 1 from project_requests pr
join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id and p.deleted_at is null
left join options o on o.tenant_id = p.tenant_id and o.id = p.state_id
where pr.request_id = $1 and coalesce(o.category, '') <> 'cancelled');

-- name: HasRequest :one
select exists (select 1 from project_requests where project_id = $1);

-- name: SponsorAndUnit :one
select
(select sh.member_id from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
   where sh.element_id = $1 and r.key = 'sponsor' and sh.member_id is not null order by sh.created_at limit 1) as sponsor_id,
(select sh.holder_unit_id from role_assignments sh where sh.element_id = $1 and sh.holder_unit_id is not null order by sh.created_at limit 1) as unit_id;

-- name: LinkRequest :exec
insert into project_requests (tenant_id, project_id, request_id) values (app_tenant(), $1, $2) on conflict do nothing;
