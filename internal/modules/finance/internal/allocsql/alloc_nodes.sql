-- name: LoadNodes :many
select a.id, a.period_id, a.parent_id, a.kind, a.org_unit_id, a.element_id,
       coalesce(u.name, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then nullif(coalesce(e.ref, '') || ' ' || coalesce(e.title, ''), ' ') else sqlc.arg(hidden_label)::text end, a.name, '')::text as label, (not coalesce((e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())), false))::boolean as restricted,
       u.code as unit_code, mg.display_name as manager_name, a.nature, a.funding_source_id, a.cost_category_id, a.end_policy,
       case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then a.note else '' end::text as note, a.archived,
       coalesce((select sum(m.amount_cents) from budget_movements m where m.allocation_id = a.id), 0)::bigint as allocated_cents
from budget_allocations a
left join org_units u on u.tenant_id = a.tenant_id and u.id = a.org_unit_id
left join members mg on mg.tenant_id = u.tenant_id and mg.id = u.manager_id
left join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where a.period_id::text = sqlc.arg(period_id)::text;

-- name: NodeLinkedBudgets :many
select b.allocation_id,
       coalesce(sum((l.amount_cents
	+ coalesce((select sum(t.amount_cents) from budget_transfers t where t.to_line_id = l.id and t.status = 'approved'), 0)
	- coalesce((select sum(t.amount_cents) from budget_transfers t where t.from_line_id = l.id and t.status = 'approved'), 0))) filter (where b.kind <> 'forecast'), 0)::bigint as approved_cents,
       coalesce(sum((l.amount_cents
	+ coalesce((select sum(t.amount_cents) from budget_transfers t where t.to_line_id = l.id and t.status = 'approved'), 0)
	- coalesce((select sum(t.amount_cents) from budget_transfers t where t.from_line_id = l.id and t.status = 'approved'), 0))) filter (where b.kind = 'forecast'), 0)::bigint as forecast_cents
from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
where b.allocation_id in (select id from budget_allocations where period_id = sqlc.arg(period_id)) and b.status = 'approved'
  and (l.period is null or (l.period >= date_trunc('month', sqlc.arg(period_start)::date)::date and l.period <= sqlc.arg(period_end)::date))
group by b.allocation_id;

-- name: NodePendingBudgets :many
select b.allocation_id, coalesce(sum(l.amount_cents), 0)::bigint as pending_cents
from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
where b.allocation_id in (select id from budget_allocations where period_id = sqlc.arg(period_id)) and b.status = 'submitted' and b.kind <> 'forecast'
  and (l.period is null or (l.period >= date_trunc('month', sqlc.arg(period_start)::date)::date and l.period <= sqlc.arg(period_end)::date))
group by b.allocation_id;

-- name: NodeSpent :many
select a.id, coalesce(sum(r.amount_base_cents) filter (where r.kind = 'actual'), 0)::bigint as spent_cents,
       coalesce(sum(r.amount_base_cents) filter (where r.kind = 'committed'), 0)::bigint as orders_cents
from budget_allocations a
join lateral finance_family(a.element_id) f(id) on true
join cost_rollups r on r.element_id = f.id and r.period >= date_trunc('month', sqlc.arg(period_start)::date)::date and r.period <= sqlc.arg(period_end)::date
where a.period_id = sqlc.arg(period_id) and a.kind = 'element' group by a.id;

-- name: ManagedOrgUnits :many
select managed_org_units(sqlc.arg(member_id)::uuid)::text as org_unit_id;

-- name: NodeBudgets :many
select b.allocation_id, b.id, b.kind, b.version, b.status,
       coalesce((select sum((l.amount_cents
	+ coalesce((select sum(t.amount_cents) from budget_transfers t where t.to_line_id = l.id and t.status = 'approved'), 0)
	- coalesce((select sum(t.amount_cents) from budget_transfers t where t.from_line_id = l.id and t.status = 'approved'), 0))) from budget_lines l where l.budget_id = b.id
                 and (l.period is null or (l.period >= date_trunc('month', sqlc.arg(period_start)::date)::date and l.period <= sqlc.arg(period_end)::date))), 0)::bigint as total_cents,
       case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then coalesce(e.ref, '') else '' end::text as element_key, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then coalesce(e.title, '') else '' end::text as element_title, (not coalesce((e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())), false))::boolean as restricted
from budgets b
left join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id
left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where b.allocation_id in (select id from budget_allocations where period_id = sqlc.arg(period_id)) and b.status <> 'superseded'
order by b.version;

-- name: AllocationPeriodID :one
select period_id from budget_allocations where id::text = $1;
