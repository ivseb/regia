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

-- Le rate arrivate al loro giorno e non ancora sbloccate, nell'anno in corso: le sblocca chi segue il fondo che paga; se il
-- fondo non ha nessuno, o paga un'area, chi gestisce i budget.
-- name: InstallmentsDue :many
with paid as (
	select coalesce(r.project_id, b.element_id) as project_id, y.id as year_id, y.name as year, y.start_date, y.end_date,
		sum(budget_line_effective(l.id, l.amount_cents)) as assigned, min(f.owner_id::text) as owner_id
	from budgets b
	join fiscal_years y on y.tenant_id = b.tenant_id and y.id = b.fiscal_year_id and current_date between y.start_date and y.end_date
	join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
	left join project_requests r on r.tenant_id = b.tenant_id and r.request_id = b.element_id and r.carries_request_scope
	left join lateral budget_payer(b.allocation_id) bp on true
	left join budget_funds f on f.id = bp.fund_id
	where b.status = 'approved' and b.kind <> 'forecast'
	group by coalesce(r.project_id, b.element_id), y.id, y.name, y.start_date, y.end_date
), due as (
	select p.project_id, count(*) as n, max(d.on_day) as on_day from paid p cross join budget_release_dates rd
	cross join lateral (select make_date(s.yy, rd.month, rd.day) as on_day
		from generate_series(date_part('year', p.start_date)::int, date_part('year', p.end_date)::int) as s(yy)) d
	where d.on_day between p.start_date and least(p.end_date, current_date) group by p.project_id
)
select e.id::text as id, e.ref, e.title, p.year::text as year, due.on_day::date as due_on
from paid p join due on due.project_id = p.project_id
join elements e on e.id = p.project_id and e.deleted_at is null and e.resolved_at is null
	and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join ext_project x on x.tenant_id = e.tenant_id and x.element_id = e.id
where (p.owner_id = sqlc.arg(member_id)::text or (p.owner_id is null and sqlc.arg(prepares)::boolean))
	and p.assigned > coalesce((select sum(t.amount_cents) from project_budget_tranches t where t.project_id = p.project_id
		and not exists (select 1 from project_installments i where i.tranche_id = t.id and i.fiscal_year_id <> p.year_id)), 0)
	and due.n > (select count(*) from project_installments i where i.project_id = p.project_id and i.fiscal_year_id = p.year_id
		and (i.tranche_id is not null or i.amount_cents = 0))
order by due.on_day, e.title limit 50;
