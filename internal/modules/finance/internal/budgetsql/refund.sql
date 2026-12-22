-- name: ElementNodes :many
-- Nodi «element» non archiviati degli elementi indicati, in ordine di periodo.
select a.id, a.period_id from budget_allocations a
join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id
where a.kind = 'element' and not a.archived and a.element_id::text = any(sqlc.arg(element_ids)::text[])
order by p.start_date, a.id;

-- name: ElementKeyIfVisible :one
select (case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then coalesce(e.ref, '') else '' end)::text
from elements e where e.id = $1;

-- name: CountLinkedBudgets :one
select count(*)::int from budgets where allocation_id::text = any(sqlc.arg(allocation_ids)::text[]) and status <> 'superseded';

-- name: UnlinkElementBudgets :exec
update budgets set allocation_id = null, allocation_auto = false, allocation_declined = true
where status <> 'superseded' and allocation_id in (select id from budget_allocations where kind = 'element' and element_id::text = any(sqlc.arg(element_ids)::text[]));

-- name: InsertProjectReturn :exec
insert into project_budget_returns (tenant_id, id, project_id, return_id, batch_id, reason, total_cents, lines, created_by)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8);

-- name: ProjectReturns :many
select id, return_id, batch_id, reason, total_cents, lines, created_at
from project_budget_returns where project_id::text = $1 order by created_at desc;
