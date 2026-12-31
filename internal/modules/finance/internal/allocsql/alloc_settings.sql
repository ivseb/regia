-- name: BudgetSettings :one
select period_granularity, end_policy, transfer_threshold_cents, transfer_body_kind, free_allocation, warn_days, approval_mode
from finance_settings;

-- name: SaveBudgetSettings :exec
insert into finance_settings (tenant_id, period_granularity, end_policy, transfer_threshold_cents, transfer_body_kind, free_allocation, warn_days, approval_mode, updated_by, updated_at)
values (app_tenant(), sqlc.arg(period_granularity), sqlc.arg(end_policy), sqlc.narg(transfer_threshold_cents), sqlc.arg(transfer_body_kind), sqlc.arg(free_allocation), sqlc.arg(warn_days), sqlc.arg(approval_mode), sqlc.narg(updated_by), now())
on conflict (tenant_id) do update set period_granularity = excluded.period_granularity, end_policy = excluded.end_policy,
	transfer_threshold_cents = excluded.transfer_threshold_cents, transfer_body_kind = excluded.transfer_body_kind,
	free_allocation = excluded.free_allocation, warn_days = excluded.warn_days, approval_mode = excluded.approval_mode,
	updated_by = excluded.updated_by, updated_at = now();

-- name: ListPeriods :many
select p.id, p.fiscal_year_id, f.name as fiscal_year, p.name, p.ordinal, p.start_date, p.end_date, p.status, p.closed_at, a.id as root_id
from budget_periods p join fiscal_years f on f.tenant_id = p.tenant_id and f.id = p.fiscal_year_id
left join budget_allocations a on a.tenant_id = p.tenant_id and a.period_id = p.id and a.kind = 'root'
where (sqlc.arg(fiscal_year_id)::text = '' or p.fiscal_year_id::text = sqlc.arg(fiscal_year_id)::text) order by p.start_date;

-- name: PeriodByID :one
select p.id, p.fiscal_year_id, f.name as fiscal_year, p.name, p.ordinal, p.start_date, p.end_date, p.status, p.closed_at, a.id as root_id
from budget_periods p join fiscal_years f on f.tenant_id = p.tenant_id and f.id = p.fiscal_year_id
left join budget_allocations a on a.tenant_id = p.tenant_id and a.period_id = p.id and a.kind = 'root'
where p.id::text = $1;

-- name: LockFiscalYear :one
select name, start_date, end_date, status from fiscal_years where id::text = $1 for update;

-- name: FiscalYearHasAllocations :one
select exists (select 1 from budget_allocations a join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id
	where p.fiscal_year_id::text = $1 and (a.kind <> 'root' or exists (select 1 from budget_movements m where m.allocation_id = a.id)))::boolean as used;

-- name: FiscalYearHasMovements :one
select exists (select 1 from budget_movements m join budget_periods p on p.tenant_id = m.tenant_id and p.id = m.period_id
	where p.fiscal_year_id::text = $1)::boolean as used;

-- name: DeleteFiscalYearAllocations :exec
delete from budget_allocations where period_id in (select id from budget_periods where fiscal_year_id::text = $1);

-- name: DeleteFiscalYearPeriods :exec
delete from budget_periods where fiscal_year_id::text = $1;

-- name: AddBudgetPeriod :exec
insert into budget_periods (tenant_id, id, fiscal_year_id, name, ordinal, start_date, end_date, status)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7);

-- name: OpenBudgetPeriod :exec
update budget_periods set status = 'open' where id = $1;

-- name: LockBudgetPeriod :one
select true::boolean as locked from budget_periods where id::text = $1 for update;

-- name: PeriodUnused :one
select (not exists (select 1 from budgets b join budget_periods p on p.tenant_id = b.tenant_id and p.fiscal_year_id = b.fiscal_year_id
    where p.id = sqlc.arg(period_id)::uuid and b.status = 'approved' and b.kind <> 'forecast')
  and not exists (select 1 from allocation_transfers t join budget_allocations a on a.tenant_id = t.tenant_id and a.id = t.from_allocation_id
    where a.period_id = sqlc.arg(period_id)::uuid and t.status in ('pending', 'approved')))::boolean;
