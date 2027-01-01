-- Le decisioni ancora aperte sui soldi di un periodo che si chiude: budget e spostamenti in approvazione, promesse da confermare.
-- name: OpenDecisionsOfPeriod :many
with node as (
  select a.id, coalesce(u.name, f.name, case when e.id is null then a.name
           when e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()) then concat_ws(' ', e.ref, e.title)
           else sqlc.arg(hidden_label)::text end, '') as label
  from budget_allocations a
  left join org_units u on u.tenant_id = a.tenant_id and u.id = a.org_unit_id
  left join budget_funds f on f.tenant_id = a.tenant_id and f.id = a.fund_id
  left join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
  where a.period_id = sqlc.arg(period_id)::uuid
),
open as (
  select 'budget' as kind, b.element_id, n.label as place, '' as towards, coalesce(sum(l.amount_cents), 0) as cents
  from node n join budgets b on b.allocation_id = n.id and b.status = 'submitted' and b.kind <> 'forecast'
  join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
  join budget_periods p on p.id = sqlc.arg(period_id)::uuid
  where l.period is null or (l.period >= date_trunc('month', p.start_date)::date and l.period <= p.end_date)
  group by b.id, b.element_id, n.label
  union all
  select 'transfer', null, a.label, z.label, t.amount_cents
  from allocation_transfers t join node a on a.id = t.from_allocation_id join node z on z.id = t.to_allocation_id where t.status = 'pending'
  union all
  select 'promise', o.element_id, coalesce(f.name, u.name, ''), '', o.amount_cents
  from open_budget_promises o join budget_periods p on p.id = sqlc.arg(period_id)::uuid and o.starts_on between p.start_date and p.end_date
  left join budget_funds f on f.tenant_id = o.tenant_id and f.id = o.fund_id
  left join org_units u on u.tenant_id = o.tenant_id and u.id = o.org_unit_id
)
select o.kind::text as kind, coalesce(case when e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()) then concat_ws(' ', e.ref, e.title)
         else sqlc.arg(hidden_label)::text end, '')::text as work,
       o.place::text as place, o.towards::text as towards, o.cents::bigint as amount_cents
from open o left join elements e on e.id = o.element_id
where o.element_id is null or (e.id is not null and e.deleted_at is null)
order by o.kind, o.cents desc, 2;
