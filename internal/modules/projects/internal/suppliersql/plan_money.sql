-- name: PlanMoney :many
-- Quanto costa il piano di ogni progetto e quanti soldi ha. Ogni parte conta con la stima scritta da chi la segue; se manca, con
-- quella dell'area toccata da cui nasce. Le aree toccate che non sono ancora una parte contano con la loro stima.
-- Il budget approvato comprende ciò che è promesso per gli anni dopo: il lavoro è approvato per intero, anche se quei soldi
-- arrivano più avanti. È nullo se nessun budget è approvato.
with asked as (
  select distinct p.id from unnest(sqlc.arg(project_ids)::uuid[]) p(id)
), work as (
  select a.id as project_id, a.id as element_id from asked a
  union
  select r.project_id, r.request_id from project_requests r join asked a on a.id = r.project_id where r.carries_request_scope
), parts as (
  select w.project_id, coalesce(w.estimate_cost_cents, x.estimate_cost_cents) as cents
  from ext_work_package w
  join asked a on a.id = w.project_id
  join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
  left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
  left join ext_impact x on x.tenant_id = w.tenant_id and x.element_id = coalesce(w.impact_id, w.restart_impact_id)
  where coalesce(o.category, '') <> 'cancelled'
  union all
  select pr.project_id, x.estimate_cost_cents
  from delivery_impacts x
  join project_requests pr on pr.tenant_id = x.tenant_id and pr.request_id = x.request_id and pr.carries_request_scope
  join asked a on a.id = pr.project_id
  join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null
  left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
  where coalesce(o.category, '') <> 'cancelled' and not exists (select 1 from ext_work_package w
    join elements we on we.tenant_id = w.tenant_id and we.id = w.element_id and we.deleted_at is null
    where w.project_id = pr.project_id and coalesce(w.impact_id, w.restart_impact_id) = x.element_id)
), lines as (
  select w.project_id, sum(budget_line_effective(l.id, l.amount_cents)) as cents
  from work w join budgets b on b.element_id = w.element_id and b.status = 'approved' and b.kind <> 'forecast'
  join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id group by w.project_id
), promised as (
  select w.project_id, sum(o.amount_cents) as cents from work w join open_budget_promises o on o.element_id = w.element_id group by w.project_id
)
select a.id::text as project_id,
       coalesce((select sum(p.cents) from parts p where p.project_id = a.id), 0)::bigint as cost_cents,
       (select count(*) from parts p where p.project_id = a.id)::int as parts,
       (select count(*) from parts p where p.project_id = a.id and p.cents is null)::int as missing,
       exists (select 1 from ext_milestone m join elements e on e.tenant_id = m.tenant_id and e.id = m.element_id and e.deleted_at is null
         where m.project_id = a.id) as has_milestones,
       coalesce((select (l.cents + coalesce((select r.cents from promised r where r.project_id = a.id), 0))::bigint from lines l where l.project_id = a.id), null) as approved_cents
from asked a;
