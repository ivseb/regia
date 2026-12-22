-- name: BudgetApprovedTogether :one
select fy.name as fiscal_year, b.version, b.approved_at, b.approval_request_id::text as approval_request_id
from budgets b join fiscal_years fy on fy.tenant_id = b.tenant_id and fy.id = b.fiscal_year_id
where b.element_id = $1 and b.status = 'approved' and b.kind <> 'forecast'
  and exists (select 1 from approval_steps st where st.request_id = b.approval_request_id
              and st.decision in ('approved', 'approved_with_conditions'))
order by b.approved_at desc nulls last limit 1;

-- name: BudgetTogetherCover :one
select b.element_id::text as element_id, b.approval_request_id::text as approval_request_id, fy.name as fiscal_year, b.version, b.approved_at,
	coalesce(b.kind <> 'forecast' and (select et.key from elements e join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id where e.id = b.element_id) = sqlc.arg(request_type)::text and exists (
	select 1 from approval_steps st where st.request_id = b.approval_request_id and st.decision in ('approved', 'approved_with_conditions')), false)::boolean as covers
from budgets b join fiscal_years fy on fy.tenant_id = b.tenant_id and fy.id = b.fiscal_year_id where b.id = sqlc.arg(budget_id);
