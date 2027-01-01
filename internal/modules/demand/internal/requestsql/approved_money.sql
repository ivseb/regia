-- name: ApprovedBudget :one
-- Il budget approvato di una richiesta con gli anni promessi: la stima è di tutto il lavoro e si confronta con tutti i suoi soldi.
select exists (select 1 from budgets b where b.element_id = sqlc.arg(element_id)::uuid and b.status = 'approved' and b.kind <> 'forecast')::boolean as approved,
  (coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
      where b.element_id = sqlc.arg(element_id)::uuid and b.status = 'approved' and b.kind <> 'forecast'), 0)
    + coalesce((select sum(p.amount_cents) from open_budget_promises p where p.element_id = sqlc.arg(element_id)::uuid), 0))::bigint as cents;
