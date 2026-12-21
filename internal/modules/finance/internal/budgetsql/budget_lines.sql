-- name: BudgetLines :many
-- Righe di una versione con l'importo effettivo (trasferimenti approvati) e l'uscita in attesa.
select l.id, l.cost_category_id, c.name as category, c.nature, l.org_unit_id, u.name as org_unit, l.funding_source_id, fs.name as funding_source,
  l.period, l.amount_cents, (l.amount_cents
      + coalesce((select sum(t.amount_cents) from budget_transfers t where t.to_line_id = l.id and t.status = 'approved'), 0)
      - coalesce((select sum(t.amount_cents) from budget_transfers t where t.from_line_id = l.id and t.status = 'approved'), 0))::bigint as effective_cents,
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
-- Copia le righe di una versione con i trasferimenti approvati già applicati.
insert into budget_lines (tenant_id, id, budget_id, cost_category_id, org_unit_id, funding_source_id, period, amount_cents, currency, note)
select l.tenant_id, gen_random_uuid(), sqlc.arg(new_budget_id), l.cost_category_id, l.org_unit_id, l.funding_source_id, l.period,
       greatest((l.amount_cents
      + coalesce((select sum(t.amount_cents) from budget_transfers t where t.to_line_id = l.id and t.status = 'approved'), 0)
      - coalesce((select sum(t.amount_cents) from budget_transfers t where t.from_line_id = l.id and t.status = 'approved'), 0)), 0),
       l.currency, l.note
from budget_lines l where l.budget_id = sqlc.arg(source_budget_id);
