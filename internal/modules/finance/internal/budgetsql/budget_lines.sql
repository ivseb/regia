-- name: BudgetLines :many
-- Righe di una versione con l'importo effettivo (trasferimenti approvati) e l'uscita in attesa.
select l.id, l.cost_category_id, c.name as category, c.nature, l.org_unit_id, u.name as org_unit, l.funding_source_id, fs.name as funding_source,
  l.period, l.amount_cents, budget_line_effective(l.id, l.amount_cents)::bigint as effective_cents,
  coalesce((select sum(t.amount_cents) from budget_transfers t where t.from_line_id = l.id and t.status = 'pending'), 0)::bigint as pending_out_cents,
  l.note
from budget_lines l
join cost_categories c on c.tenant_id = l.tenant_id and c.id = l.cost_category_id
left join org_units u on u.tenant_id = l.tenant_id and u.id = l.org_unit_id
left join funding_sources fs on fs.tenant_id = l.tenant_id and fs.id = l.funding_source_id
where l.budget_id = $1
order by c.nature, c.name, l.period nulls first, l.id;

-- name: CostCategoryActive :one
select active from cost_categories where id::text = $1;

-- name: InsertBudgetLine :exec
insert into budget_lines (tenant_id, id, budget_id, cost_category_id, org_unit_id, funding_source_id, period, amount_cents, currency, note)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: DeleteBudgetLines :exec
delete from budget_lines where budget_id = $1;

-- name: CopyBudgetLines :exec
-- Copia le righe di una versione con i trasferimenti approvati già applicati, e i loro importi negli anni dopo.
with src as (
  select l.*, gen_random_uuid() as new_id from budget_lines l where l.budget_id = sqlc.arg(source_budget_id)
), copied as (
  insert into budget_lines (tenant_id, id, budget_id, cost_category_id, org_unit_id, funding_source_id, period, amount_cents, currency, note)
  select l.tenant_id, l.new_id, sqlc.arg(new_budget_id), l.cost_category_id, l.org_unit_id, l.funding_source_id, l.period,
         greatest(budget_line_effective(l.id, l.amount_cents), 0), l.currency, l.note
  from src l
)
insert into budget_line_years (tenant_id, line_id, year_offset, amount_cents)
select y.tenant_id, l.new_id, y.year_offset, y.amount_cents from src l join budget_line_years y on y.tenant_id = l.tenant_id and y.line_id = l.id;

-- name: BudgetLaterAmounts :many
select y.line_id, y.year_offset, y.amount_cents from budget_line_years y join budget_lines l on l.tenant_id = y.tenant_id and l.id = y.line_id
where l.budget_id = $1 order by y.line_id, y.year_offset;

-- name: InsertLaterAmount :exec
insert into budget_line_years (tenant_id, line_id, year_offset, amount_cents) values (app_tenant(), $1, $2, $3);

-- name: PromiseLaterYears :exec
-- Gli importi degli anni dopo, approvati insieme al budget, restano promessi. Un anno già confermato non si promette di nuovo.
insert into budget_promises (tenant_id, budget_id, element_id, starts_on, year_offset, amount_cents, fund_id, org_unit_id)
select b.tenant_id, b.id, b.element_id, (f.start_date + make_interval(years => y.year_offset))::date, y.year_offset, sum(y.amount_cents)::bigint, a.fund_id, a.org_unit_id
from budgets b
join fiscal_years f on f.tenant_id = b.tenant_id and f.id = b.fiscal_year_id
join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
join budget_line_years y on y.tenant_id = l.tenant_id and y.line_id = l.id
left join lateral budget_payer(b.allocation_id) a on true
where b.id = $1 and b.kind <> 'forecast'
  and not exists (select 1 from budget_promises p where p.tenant_id = b.tenant_id and p.element_id = b.element_id and p.status = 'confirmed'
    and p.starts_on = (f.start_date + make_interval(years => y.year_offset))::date)
group by b.tenant_id, b.id, b.element_id, f.start_date, y.year_offset, a.fund_id, a.org_unit_id;

-- name: BudgetFund :one
-- Chi firma i budget pagati da un fondo, se il fondo lo dice.
select f.id, coalesce(f.body_id::text, '')::text as body_id from budgets b
cross join lateral budget_payer(b.allocation_id) a join budget_funds f on f.id = a.fund_id where b.id = $1;

-- name: BudgetPayer :one
-- Il nome del fondo o dell'area che paga; vuoto se nessuno è scelto o se i soldi sono messi da parte per quel lavoro.
select coalesce((select a.name from budgets b cross join lateral budget_payer(b.allocation_id) a where b.id = $1), '')::text as payer;
