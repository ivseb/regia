-- name: FiscalYears :many
select f.id, f.name, f.start_date, f.end_date, f.status, f.envelope_cents,
       coalesce(sum(budget_line_effective(l.id, l.amount_cents)) filter (where b.status = 'approved' and b.kind <> 'forecast'), 0)::bigint as allocated,
       coalesce(sum(l.amount_cents) filter (where b.status in ('draft','submitted') and b.kind <> 'forecast'), 0)::bigint as requested,
       count(distinct b.element_id) filter (where b.kind <> 'forecast') as budgets
from fiscal_years f
left join budgets b on b.tenant_id = f.tenant_id and b.fiscal_year_id = f.id
left join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
group by f.tenant_id, f.id order by f.start_date desc;

-- name: LockFiscalYear :one
select name, start_date, end_date, status, envelope_cents from fiscal_years where id = $1 for update;

-- name: FiscalYearOverlaps :one
select exists (select 1 from fiscal_years where id::text <> sqlc.arg(id)::text and start_date <= sqlc.arg(end_date) and end_date >= sqlc.arg(start_date));

-- name: InsertFiscalYear :exec
insert into fiscal_years (tenant_id, id, name, start_date, end_date, base_currency, status, envelope_cents)
values (app_tenant(), $1, $2, $3, $4, (select base_currency from tenants where id = app_tenant()), $5, $6);

-- name: CopyReleasePeriods :exec
insert into budget_release_periods (fiscal_year_id, starts_on, ends_on) select sqlc.arg(year_id)::uuid, s.starts_on, s.ends_on from suggested_release_periods(sqlc.arg(year_id)::uuid) s;

-- name: UpdateFiscalYear :exec
update fiscal_years set name = $2, start_date = $3, end_date = $4, status = $5, envelope_cents = $6 where id = $1;
