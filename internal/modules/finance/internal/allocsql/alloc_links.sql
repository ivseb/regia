-- name: FinanceVisibility :one
select coalesce(current_setting('app.finance', true), '')::text as value;

-- name: SetFinanceVisibility :exec
select set_config('app.finance', sqlc.arg(value)::text, true);

-- name: AllocationForCommit :one
select p.id, p.start_date, p.end_date, coalesce(u.name, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then nullif(coalesce(e.ref, ''), '') else sqlc.arg(hidden_label)::text end, nullif(a.name, ''), 'Plafond')::text as label
from budget_allocations a join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id
left join org_units u on u.tenant_id = a.tenant_id and u.id = a.org_unit_id
left join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where a.id = sqlc.arg(allocation_id);

-- name: PeriodOfNode :one
select period_id from budget_allocations where id = $1;

-- name: CommitTotals :one
select
	coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
	          where b.allocation_id = sqlc.arg(allocation_id) and b.status = 'approved' and b.kind <> 'forecast' and b.id <> sqlc.arg(budget_id)
	            and not exists (select 1 from budgets me where me.id = sqlc.arg(budget_id) and me.element_id = b.element_id and me.fiscal_year_id = b.fiscal_year_id)
	            and (l.period is null or (l.period >= date_trunc('month', sqlc.arg(period_start)::date)::date and l.period <= sqlc.arg(period_end)::date))), 0)::bigint as others,
	coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budget_lines l where l.budget_id = sqlc.arg(budget_id)
	          and (l.period is null or (l.period >= date_trunc('month', sqlc.arg(period_start)::date)::date and l.period <= sqlc.arg(period_end)::date))), 0)::bigint as mine;

-- name: BudgetForCommit :one
select element_id, (kind = 'forecast')::boolean as forecast from budgets where id = $1;

-- name: RequestingUnit :one
select requesting_unit_id from ext_demand where element_id::text = $1;

-- name: ProposedAllocation :one
with recursive chain(id, parent_id, depth) as (
		select o.id, o.parent_id, 0 from org_units o where o.id::text = sqlc.arg(unit)::text
		union all select o.id, o.parent_id, c.depth + 1 from org_units o join chain c on o.id = c.parent_id)
select a.id, u.name
from chain c join org_units u on u.id = c.id
join budget_allocations a on a.org_unit_id = c.id and a.kind = 'unit' and not a.archived
join budget_periods bp on bp.tenant_id = a.tenant_id and bp.id = a.period_id and bp.fiscal_year_id::text = sqlc.arg(fiscal_year)::text and bp.status <> 'closed'
order by c.depth, bp.start_date limit 1;

-- Il fondo da cui pagare un lavoro che costa così: fra quelli che lo accettano, il più adatto è quello con la soglia più alta.
-- name: ProposedFund :one
select a.id, f.name from budget_funds f
join budget_allocations a on a.tenant_id = f.tenant_id and a.fund_id = f.id and not a.archived
join budget_periods bp on bp.tenant_id = a.tenant_id and bp.id = a.period_id and bp.fiscal_year_id::text = sqlc.arg(fiscal_year)::text and bp.status <> 'closed'
where not f.archived and sqlc.arg(cents)::bigint > coalesce(f.propose_over_cents, 0)
order by f.propose_over_cents desc nulls last, bp.start_date, f.name limit 1;

-- Quanto costa una richiesta secondo la sua stima, se è nella valuta dell'organizzazione.
-- name: RequestEstimate :one
select coalesce(d.estimate_high_cents, d.estimate_low_cents, 0)::bigint as cents from ext_demand d join tenants t on t.id = d.tenant_id
where d.element_id::text = sqlc.arg(element_id)::text and d.currency = t.base_currency;

-- name: BudgetForLink :one
select element_id, fiscal_year_id, status from budgets where id::text = $1 for update;

-- name: UnlinkBudgetAllocation :exec
update budgets set allocation_id = null, allocation_auto = false, allocation_declined = true where id::text = $1;

-- name: LinkBudgetAllocation :exec
update budgets set allocation_id = sqlc.arg(allocation_id), allocation_auto = false where id::text = sqlc.arg(budget_id)::text;

-- name: AllocationLinkAllowed :one
select exists (select 1 from budget_allocations a join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id
	where a.id::text = sqlc.arg(allocation_id)::text and p.fiscal_year_id::text = sqlc.arg(fiscal_year_id)::text
	  and ((a.kind = 'element' and a.element_id::text = sqlc.arg(element_id)::text) or (a.kind in ('unit', 'fund') and not a.archived)))::boolean as ok;

-- name: ElementByRef :one
select e.id from elements e join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where (e.id::text = sqlc.arg(ref)::text or e.id = (select element_ref_id(sqlc.arg(ref)::text))) and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()));

-- name: BudgetAllocationLink :one
select b.allocation_id, b.element_id, b.fiscal_year_id
from budgets b join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id
where b.id::text = $1 and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()));

-- name: ElementAllocationOptions :many
with recursive chain(id, parent_id, depth) as (
		select o.id, o.parent_id, 0 from org_units o
		 where o.id = (select d.requesting_unit_id from ext_demand d where d.element_id::text = sqlc.arg(element_id)::text)
		union all select o.id, o.parent_id, c.depth + 1 from org_units o join chain c on o.id = c.parent_id)
select a.id, p.id as period_id, p.name as period, coalesce((select sum(m.amount_cents) from budget_movements m where m.allocation_id = a.id), 0)::bigint as allocated_cents,
	f.name as fiscal_year, f.id as fiscal_year_id, p.status as period_status, p.start_date, p.end_date,
	coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
	          where b.allocation_id = a.id and b.status = 'approved' and b.kind <> 'forecast' and b.id::text <> sqlc.arg(budget_id)::text
	            and not exists (select 1 from budgets me where me.id::text = sqlc.arg(budget_id)::text and me.element_id = b.element_id and me.fiscal_year_id = b.fiscal_year_id)
	            and (l.period is null or (l.period >= date_trunc('month', p.start_date)::date and l.period <= p.end_date))), 0)::bigint as others_cents,
	coalesce((select sum(l.amount_cents) from budget_lines l where l.budget_id::text = sqlc.arg(budget_id)::text
	          and (l.period is null or (l.period >= date_trunc('month', p.start_date)::date and l.period <= p.end_date))), 0)::bigint as mine_cents,
	(a.id::text = sqlc.arg(linked_id)::text)::boolean as linked, a.kind, coalesce(u.name, a.name, '')::text as label, a.fund_id, bf.propose_over_cents,
	coalesce((select sum(m.amount_cents) from budget_movements m join budget_allocations c on c.tenant_id = m.tenant_id and c.id = m.allocation_id
	          where c.parent_id = a.id), 0)::bigint as distributed_cents,
	coalesce((select c.depth from chain c where c.id = a.org_unit_id), -1)::int as depth,
	coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
	          where b.allocation_id = a.id and b.status = 'submitted' and b.kind <> 'forecast' and b.id::text <> sqlc.arg(budget_id)::text
	            and not exists (select 1 from budgets me where me.id::text = sqlc.arg(budget_id)::text and me.element_id = b.element_id and me.fiscal_year_id = b.fiscal_year_id)
	            and (l.period is null or (l.period >= date_trunc('month', p.start_date)::date and l.period <= p.end_date))), 0)::bigint as pending_cents
from budget_allocations a join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id
join fiscal_years f on f.tenant_id = p.tenant_id and f.id = p.fiscal_year_id
left join org_units u on u.tenant_id = a.tenant_id and u.id = a.org_unit_id
left join budget_funds bf on bf.tenant_id = a.tenant_id and bf.id = a.fund_id
where (a.element_id::text = sqlc.arg(element_id)::text or a.kind = 'fund' or (a.kind = 'unit' and (sqlc.arg(all_units)::bool or a.org_unit_id in (select id from chain))))
  and (sqlc.arg(fiscal_year)::text = '' or f.id::text = sqlc.arg(fiscal_year)::text) and (a.id::text = sqlc.arg(linked_id)::text or (not a.archived and p.status <> 'closed'))
order by array_position(array['element', 'fund', 'unit'], a.kind), coalesce((select c.depth from chain c where c.id = a.org_unit_id), 1000), u.name, a.name, p.start_date;

-- name: BudgetAllocationAuto :one
select allocation_auto from budgets where id::text = $1;

-- name: NodePath :many
with recursive up as (
		select a.id, a.parent_id, 0 as lvl from budget_allocations a where a.id::text = sqlc.arg(id)::text
		union all select p.id, p.parent_id, up.lvl + 1 from up join budget_allocations p on p.id = up.parent_id
	)
select coalesce(u.name, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then nullif(coalesce(e.ref, '') || ' ' || coalesce(e.title, ''), ' ') else sqlc.arg(hidden_label)::text end, a.name, '')::text as label
from up join budget_allocations a on a.id = up.id
left join org_units u on u.tenant_id = a.tenant_id and u.id = a.org_unit_id
left join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where up.lvl > 0 and a.kind <> 'root' order by up.lvl desc;
