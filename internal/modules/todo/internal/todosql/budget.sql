-- name: BudgetAskedRecently :one
select exists (select 1 from notifications where element_id = sqlc.arg(element_id)::uuid and kind = sqlc.arg(kind)
	and payload->>'event' = sqlc.arg(event)::text and created_at > now() - make_interval(secs => sqlc.arg(secs)::float8))::boolean as asked;

-- name: BudgetPreparers :many
select distinct m.id::text from members m
where m.status = 'active' and exists (
	select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
	where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id)
	  and sqlc.arg(permission)::text = any(ro.permissions));

-- name: BudgetAsks :many
select distinct on (e.id) e.id::text as id, e.ref, e.title, coalesce(o.name, '')::text as state,
	coalesce(m.display_name, '')::text as requested_by, n.created_at
from notifications n
join elements e on e.tenant_id = n.tenant_id and e.id = n.element_id and e.deleted_at is null and e.resolved_at is null
	and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join members m on m.tenant_id = n.tenant_id and m.id = n.actor_id
where n.member_id = sqlc.arg(member_id) and n.kind = sqlc.arg(kind) and n.payload->>'event' = sqlc.arg(event)::text
order by e.id, n.created_at desc
limit 200;

-- Il budget ricevuto da chi guida un'area con altre unità sotto, finché non lo divide o non segna l'avviso come letto
-- (può anche non dividerlo). Un'area senza unità sotto non ha niente da fare: le basta l'avviso.
-- name: AreaBudgets :many
select distinct on (a.id) n.id::text as id, u.name as unit, p.id::text as period_id, p.name as period, n.created_at,
	coalesce((select sum(v.amount_cents) from budget_movements v where v.allocation_id = a.id), 0)::bigint as amount_cents
from notifications n
join budget_allocations a on a.tenant_id = n.tenant_id and a.id = (n.payload->>'node_id')::uuid and not a.archived
join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id and p.status = 'open'
join org_units u on u.tenant_id = a.tenant_id and u.id = a.org_unit_id and u.manager_id = n.member_id
where n.member_id = sqlc.arg(member_id) and n.kind = sqlc.arg(kind) and n.payload->>'event' = sqlc.arg(event)::text and n.read_at is null
	and exists (select 1 from org_units c where c.tenant_id = u.tenant_id and c.parent_id = u.id and not c.archived)
	and not exists (select 1 from budget_allocations c join budget_movements v on v.tenant_id = c.tenant_id and v.allocation_id = c.id
		where c.parent_id = a.id and c.kind = 'unit' and not c.archived)
order by a.id, n.created_at desc
limit 50;

-- name: LastBudgetOutcome :one
select coalesce(case when b.status = 'draft' then
		case ar.status when 'rejected' then 'rejected' when 'deferred' then 'deferred' when 'cancelled' then 'withdrawn' end end, '')::text as outcome
from budgets b left join approval_requests ar on ar.tenant_id = b.tenant_id and ar.id = b.approval_request_id
where b.element_id = sqlc.arg(element_id) and b.kind <> 'forecast' and b.status <> 'superseded'
order by b.version desc, b.created_at desc limit 1;
