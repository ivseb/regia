-- name: BaseCurrency :one
select base_currency from tenants where id = app_tenant();

-- name: GetSettings :one
select labor_category_id, portfolio_fiscal_year_id, portfolio_basis, alert_thresholds from finance_settings;

-- name: SaveSettings :exec
insert into finance_settings (tenant_id, labor_category_id, portfolio_fiscal_year_id, portfolio_basis, alert_thresholds, updated_by, updated_at)
values (app_tenant(), sqlc.narg(labor_category_id), sqlc.narg(portfolio_fiscal_year_id), sqlc.arg(portfolio_basis), sqlc.arg(alert_thresholds), sqlc.narg(updated_by), now())
on conflict (tenant_id) do update set labor_category_id = excluded.labor_category_id, portfolio_fiscal_year_id = excluded.portfolio_fiscal_year_id,
	portfolio_basis = excluded.portfolio_basis, alert_thresholds = excluded.alert_thresholds, updated_by = excluded.updated_by, updated_at = now();

-- name: CostCategoryExists :one
select exists (select 1 from cost_categories where id::text = $1);

-- name: FiscalYearExists :one
select exists (select 1 from fiscal_years where id::text = $1);

-- name: PortfolioEligible :one
select exists (select 1 from fiscal_years where id = $1 and start_date <= current_date and end_date >= current_date and status <> 'closed')
and not exists (select 1 from finance_settings where portfolio_fiscal_year_id is not null)
and not exists (select 1 from portfolio_settings where budget_cents is not null);

-- name: PortfolioEnvelope :one
select f.envelope_cents, coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budgets b
		join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
		where b.fiscal_year_id = f.id and b.status = 'approved' and b.kind <> 'forecast'), 0)::bigint as allocated
from fiscal_years f where f.id = $1;

-- name: SavePortfolioBudget :exec
insert into portfolio_settings (tenant_id, budget_cents, updated_by, updated_at) values (app_tenant(), sqlc.narg(budget_cents), sqlc.narg(updated_by), now())
on conflict (tenant_id) do update set budget_cents = excluded.budget_cents, updated_by = excluded.updated_by, updated_at = now();

-- Il budget approvato comprende i soldi promessi per gli anni dopo.
-- name: BudgetFacts :one
select
	coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
	          where b.element_id = $1 and b.status = 'approved' and b.kind <> 'forecast'), 0)::bigint
	+ coalesce((select sum(p.amount_cents) from open_budget_promises p where p.element_id = $1), 0)::bigint as budget,
	coalesce((select sum(r.amount_base_cents) from cost_rollups r where r.element_id in (select id from finance_family($1)) and r.kind = 'actual'), 0)::bigint as actual;

-- name: ConvertAmount :one
select round(sqlc.arg(amount)::bigint::numeric * rate_to_base)::bigint as converted, rate_to_base::text as rate from exchange_rates
where currency = sqlc.arg(currency) and valid_on <= sqlc.arg(on_date) order by valid_on desc limit 1;
