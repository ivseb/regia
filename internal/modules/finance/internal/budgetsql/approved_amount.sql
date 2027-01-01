-- Il totale da approvare comprende gli anni dopo.
-- name: SubmittedBudgetForUpdate :one
select b.id, (coalesce((select sum(l.amount_cents) from budget_lines l where l.budget_id = b.id), 0)
    + coalesce((select sum(y.amount_cents) from budget_lines l join budget_line_years y on y.line_id = l.id where l.budget_id = b.id), 0))::bigint as total_cents
from budgets b where b.approval_request_id = sqlc.arg(request_id)::uuid and b.status = 'submitted' for update;

-- name: SetApprovedTarget :exec
update budgets set approved_target_cents = $2, reduction_reason = $3 where id = $1;

-- name: ApprovedTargetState :one
select b.approved_target_cents, b.element_id, b.created_by, coalesce(b.reduction_reason, '')::text as reason,
  (coalesce((select sum(l.amount_cents) from budget_lines l where l.budget_id = b.id), 0)
    + coalesce((select sum(y.amount_cents) from budget_lines l join budget_line_years y on y.line_id = l.id where l.budget_id = b.id), 0))::bigint as total_cents
from budgets b where b.id = $1;

-- name: SetLineAmount :exec
update budget_lines set amount_cents = $2 where id = $1;

-- name: SetLaterAmount :exec
update budget_line_years set amount_cents = $3 where line_id = $1 and year_offset = $2;

-- name: AddLaterAmount :exec
insert into budget_line_years (tenant_id, line_id, year_offset, amount_cents) values (app_tenant(), $1, 1, $2);

-- name: DropLaterAmount :exec
delete from budget_line_years where line_id = $1 and year_offset = $2;

-- name: ReduceBudgetToTarget :exec
update budgets set presented_cents = $2, approved_target_cents = null where id = $1;

-- name: ElementTitle :one
select title from elements where id = $1;

-- name: SubmittedBudgetLinks :one
select approval_request_id, allocation_id
from budgets where id = $1 and status = 'submitted';

-- name: DecisionAllocation :one
-- Le stesse somme di ElementAllocations, ma per il nodo del budget (anche se non è quello proposto dall'unità richiedente).
-- L'etichetta del nome nascosto arriva dal chiamante, nella lingua del contesto.
select coalesce(u.name, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))
                             then nullif(coalesce(e.ref, ''), '') else sqlc.arg(restricted_label)::text end, nullif(a.name, ''), 'Plafond')::text as area,
  coalesce((select sum(m.amount_cents) from budget_movements m where m.allocation_id = a.id), 0)::bigint as allocated,
  coalesce((select sum(m.amount_cents) from budget_movements m join budget_allocations c on c.tenant_id = m.tenant_id and c.id = m.allocation_id
            where c.parent_id = a.id), 0)::bigint as distributed,
  coalesce((select sum(budget_line_effective(l.id, l.amount_cents))
            from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
            where b.allocation_id = a.id and b.status = 'approved' and b.kind <> 'forecast' and b.id::text <> sqlc.arg(budget_id)::text
              and not exists (select 1 from budgets me where me.id::text = sqlc.arg(budget_id)::text and me.element_id = b.element_id and me.fiscal_year_id = b.fiscal_year_id)
              and (l.period is null or (l.period >= date_trunc('month', p.start_date)::date and l.period <= p.end_date))), 0)::bigint as others,
  coalesce((select sum(budget_line_effective(l.id, l.amount_cents))
            from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
            where b.allocation_id = a.id and b.status = 'submitted' and b.kind <> 'forecast' and b.id::text <> sqlc.arg(budget_id)::text
              and not exists (select 1 from budgets me where me.id::text = sqlc.arg(budget_id)::text and me.element_id = b.element_id and me.fiscal_year_id = b.fiscal_year_id)
              and (l.period is null or (l.period >= date_trunc('month', p.start_date)::date and l.period <= p.end_date))), 0)::bigint as pending
from budget_allocations a join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id
left join org_units u on u.tenant_id = a.tenant_id and u.id = a.org_unit_id
left join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
where a.id::text = sqlc.arg(allocation_id)::text;
