-- name: CeilingInputs :one
-- Plafond dell'esercizio, genere del budget, approvati degli altri elementi e totale del budget.
select f.envelope_cents, b.kind,
  coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budgets x join budget_lines l on l.tenant_id = x.tenant_id and l.budget_id = x.id
            where x.fiscal_year_id = b.fiscal_year_id and x.status = 'approved' and x.kind <> 'forecast'
              and x.id <> b.id and x.element_id <> b.element_id), 0)::bigint as others_cents,
  coalesce((select sum(l.amount_cents) from budget_lines l where l.budget_id = b.id), 0)::bigint as mine_cents
from budgets b join fiscal_years f on f.tenant_id = b.tenant_id and f.id = b.fiscal_year_id
where b.id::text = $1;

-- name: YearEnvelope :one
select f.envelope_cents,
  coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
            where b.fiscal_year_id = f.id and b.status = 'approved' and b.kind <> 'forecast'), 0)::bigint as approved_cents
from fiscal_years f where f.id::text = $1;

-- name: UnassignedBudgets :many
-- Budget approvati senza nodo; le voci riservate restano nell'elenco ma senza chiave né titolo.
select b.id, b.kind, b.version,
  (case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then coalesce(e.ref, '') else '' end)::text as element_key,
  (case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then coalesce(e.title, '') else '' end)::text as element_title,
  (not (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())))::bool as restricted,
  coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budget_lines l where l.budget_id = b.id), 0)::bigint as total_cents
from budgets b left join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id
where b.fiscal_year_id::text = $1 and b.status = 'approved' and b.kind <> 'forecast' and b.allocation_id is null
order by 7 desc, b.id;
