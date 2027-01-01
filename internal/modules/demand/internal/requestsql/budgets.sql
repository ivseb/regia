-- approved_cents comprende ciò che è promesso per gli anni dopo: il lavoro è approvato per intero, e le stime delle sue parti valgono tutti gli anni.
-- name: BudgetState :one
with els as (
    select sqlc.arg(element_id)::uuid as id
    union
    select pr.request_id from project_requests pr where pr.project_id = sqlc.arg(element_id) and pr.carries_request_scope
),
fy as (
    select bp.fiscal_year_id from ext_demand d join budget_periods bp on bp.tenant_id = d.tenant_id and bp.id = d.budget_period_id
    where d.element_id = sqlc.arg(element_id)
),
scope as (
    select b.status, b.version, b.created_at, b.element_id from budgets b
    where b.element_id in (select id from els) and b.kind <> 'forecast' and b.status <> 'superseded'
      and (not exists (select 1 from fy) or b.fiscal_year_id in (select fiscal_year_id from fy))
)
select exists (select 1 from scope where status = 'approved') as approved,
       (coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budget_lines l join budgets b on b.tenant_id = l.tenant_id and b.id = l.budget_id
                 where b.element_id in (select id from els) and b.status = 'approved' and b.kind <> 'forecast'), 0)
        + coalesce((select sum(o.amount_cents) from open_budget_promises o where o.element_id in (select id from els)), 0))::bigint as approved_cents,
       coalesce((select status from scope order by (element_id = sqlc.arg(element_id)) desc, version desc, created_at desc limit 1), '')::text as status,
       coalesce((select e.ref from scope x join elements e on e.id = x.element_id join spaces s on s.id = e.space_id
                 order by (x.element_id = sqlc.arg(element_id)) desc, x.version desc limit 1), '')::text as element_key;

-- name: PendingBudget :one
with els as (
    select sqlc.arg(element_id)::uuid as id
    union
    select pr.request_id from project_requests pr where pr.project_id = sqlc.arg(element_id) and pr.carries_request_scope
)
select coalesce(fy.name, '') as fiscal_year, b.status,
       coalesce((select sum(l.amount_cents) from budget_lines l where l.budget_id = b.id), 0)::bigint as total_cents
from budgets b left join fiscal_years fy on fy.tenant_id = b.tenant_id and fy.id = b.fiscal_year_id
where b.element_id in (select id from els) and b.kind <> 'forecast' and b.status in ('draft', 'submitted')
order by (b.element_id = sqlc.arg(element_id)) desc, b.version desc, b.created_at desc limit 1;

-- name: LatestBudgetTotal :one
select coalesce(sum(budget_line_effective(l.id, l.amount_cents)), 0)::bigint as total_cents
from budget_lines l where l.budget_id = (
    select b.id from budgets b where b.element_id = $1 and b.kind <> 'forecast' and b.status <> 'superseded'
    order by b.version desc, b.created_at desc limit 1
);
