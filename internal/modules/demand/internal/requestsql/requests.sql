-- name: EstimateHigh :one
select estimate_high_cents from ext_demand where element_id = $1;

-- name: CountSponsors :one
select count(*) from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
where sh.element_id = $1 and r.key = 'sponsor';

-- name: ApprovalFacts :one
select estimate_high_cents, driver from ext_demand where element_id = $1;

-- name: ListFacts :many
select e.id, e.body_text, e.start_at, e.due_at, d.estimate_low_cents, d.estimate_high_cents,
       d.estimate_effort_days, d.driver, u.name as requesting_unit,
       d.is_mandatory, d.regulatory_deadline, d.desired_date, d.currency, d.score,
       (select count(*) from request_questions q where q.tenant_id = e.tenant_id and q.element_id = e.id and q.answer is null)::int as open_questions,
       coalesce(d.estimate_verified_at is not null and d.estimate_verified_low_cents is not distinct from d.estimate_low_cents
        and d.estimate_verified_high_cents is not distinct from d.estimate_high_cents, false)::boolean as estimate_verified,
       coalesce(m.decided, false)::boolean as decided, coalesce(m.cents, 0)::bigint as decided_cents
from elements e
left join ext_demand d on d.tenant_id = e.tenant_id and d.element_id = e.id
left join org_units u on u.tenant_id = d.tenant_id and u.id = d.requesting_unit_id
-- Gli stessi soldi di ApprovedBudget: il budget approvato con gli anni promessi.
left join lateral (
  select true as decided, sum(budget_line_effective(l.id, l.amount_cents))
      + coalesce((select sum(p.amount_cents) from open_budget_promises p where p.element_id = e.id), 0) as cents
  from budgets b left join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
  where b.tenant_id = e.tenant_id and b.element_id = e.id and b.status = 'approved' and b.kind <> 'forecast'
  group by b.tenant_id
) m on true
where e.id = any(sqlc.arg(ids)::uuid[]);

-- name: CreateData :exec
insert into ext_demand (tenant_id, element_id) values (app_tenant(), $1);

-- name: UpdateData :exec
update ext_demand set
    requesting_unit_id   = case when sqlc.narg(requesting_unit_id)::text = '' then null
                               else coalesce(sqlc.narg(requesting_unit_id)::text::uuid, requesting_unit_id) end,
    driver               = case when sqlc.narg(driver)::text = '' then null
                               else coalesce(sqlc.narg(driver)::text, driver) end,
    is_mandatory         = coalesce(sqlc.narg(is_mandatory), is_mandatory),
    regulatory_deadline  = case when sqlc.narg(regulatory_deadline)::text = '' then null
                               else coalesce(sqlc.narg(regulatory_deadline)::text::date, regulatory_deadline) end,
    desired_date         = case when sqlc.narg(desired_date)::text = '' then null
                               else coalesce(sqlc.narg(desired_date)::text::date, desired_date) end,
    estimate_low_cents   = case when 'estimate_low_cents' = any(sqlc.arg(clear_fields)::text[]) then null
                               else coalesce(sqlc.narg(estimate_low_cents), estimate_low_cents) end,
    estimate_high_cents  = case when 'estimate_high_cents' = any(sqlc.arg(clear_fields)::text[]) then null
                               else coalesce(sqlc.narg(estimate_high_cents), estimate_high_cents) end,
    estimate_effort_days = case when 'estimate_effort_days' = any(sqlc.arg(clear_fields)::text[]) then null
                               else coalesce(sqlc.narg(estimate_effort_days), estimate_effort_days) end,
    currency             = coalesce(sqlc.narg(currency), currency),
    budget_period_id     = case when sqlc.narg(budget_period_id)::text = '' then null
                               else coalesce(sqlc.narg(budget_period_id)::text::uuid, budget_period_id) end
where element_id = sqlc.arg(element_id);

-- name: ViewData :one
select d.requesting_unit_id, u.name as requesting_unit, d.driver, d.is_mandatory, d.regulatory_deadline, d.desired_date,
       d.estimate_low_cents, d.estimate_high_cents, d.estimate_effort_days, d.currency, d.score,
       d.budget_period_id, bp.name as budget_period,
       exists (select 1 from status_reports sr where sr.element_id = d.element_id and sr.status = 'submitted')::boolean as reported
from ext_demand d left join org_units u on u.tenant_id = d.tenant_id and u.id = d.requesting_unit_id
left join budget_periods bp on bp.tenant_id = d.tenant_id and bp.id = d.budget_period_id
where d.element_id = $1;

-- name: DataForLocks :one
select requesting_unit_id, driver, is_mandatory, regulatory_deadline,
       desired_date, estimate_low_cents, estimate_high_cents, estimate_effort_days, currency
from ext_demand where element_id = $1;

-- name: UnitName :one
select name from org_units where id = $1;

-- name: LinkedBudgetUnits :many
-- Le unità da cui attingono i budget della richiesta ancora validi. Chi non legge gli stanziamenti (app.finance)
-- riceve comunque una riga, senza il nome: che il budget sia collegato lo deve sapere.
select distinct coalesce(u.name, '')::text as unit from budgets b
left join budget_allocations a on a.tenant_id = b.tenant_id and a.id = b.allocation_id
left join org_units u on u.tenant_id = a.tenant_id and u.id = a.org_unit_id
where b.element_id = $1 and b.status <> 'superseded' and b.allocation_id is not null order by unit;

-- name: ApprovedAmount :one
select amount_cents from approval_requests
where element_id = $1 and subject = 'stage_gate' and status in ('approved', 'approved_with_conditions')
order by closed_at desc nulls last limit 1;

-- name: LockEstimates :one
select estimate_low_cents, estimate_high_cents, estimate_effort_days, is_mandatory from ext_demand where element_id = $1 for update;

-- name: ListColumns :many
select d.element_id, u.name as unit, sponsor.display_name as sponsor_member, sponsor.name as sponsor_group,
       d.estimate_low_cents, d.estimate_high_cents, d.regulatory_deadline, d.is_mandatory, d.score,
       greatest(0, floor(extract(epoch from now() - coalesce(
          (select max(a.created_at) from activities a where a.element_id = d.element_id and a.kind in ('state', 'created')), e.created_at)) / 86400))::int as days_in_state
from ext_demand d
join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = d.tenant_id and e.id = d.element_id
left join org_units u on u.tenant_id = d.tenant_id and u.id = d.requesting_unit_id
left join lateral (
    select m.display_name, g.name from role_assignments sh
    join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'sponsor'
    left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
    left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
    where sh.element_id = d.element_id
    order by coalesce(m.display_name, g.name) limit 1
) sponsor on true
where d.element_id = any(sqlc.arg(ids)::uuid[]);

-- name: FreezeSetting :one
select freeze_after_portfolio from demand_settings;

-- name: WriteFreeze :exec
insert into demand_settings (tenant_id, freeze_after_portfolio, updated_by, updated_at)
values (app_tenant(), $1, $2, now())
on conflict (tenant_id) do update set freeze_after_portfolio = excluded.freeze_after_portfolio, updated_by = excluded.updated_by, updated_at = now();
