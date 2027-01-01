-- I soldi di ogni lavoro in un esercizio. Ogni budget e ogni costo sale alla prima richiesta o al primo progetto sopra di
-- lui (gli interventi alla loro richiesta) e da lì al suo lavoro (finance_work): richiesta e progetto stanno su una riga.
-- replaced_cents è il budget approvato che quello in attesa sostituirebbe; released_cents quello che un lavoro annullato aveva.
-- name: WorksMoney :many
with recursive cost as (
  select r.element_id, coalesce(sum(r.amount_base_cents) filter (where r.kind = 'actual'), 0) as spent,
         coalesce(sum(r.amount_base_cents) filter (where r.kind = 'committed'), 0) as orders
  from cost_rollups r where r.period >= date_trunc('month', sqlc.arg(year_start)::date)::date and r.period <= sqlc.arg(year_end)::date group by r.element_id
), budget as (
  select b.element_id, coalesce(sum(budget_line_effective(l.id, l.amount_cents)) filter (where b.status = 'approved'), 0) as approved,
         coalesce(sum(l.returned_cents) filter (where b.status = 'approved'), 0) as returned,
         coalesce(sum(l.amount_cents) filter (where b.status = 'submitted'), 0) as pending,
         bool_or(b.status = 'submitted') as revised
  from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
  where b.fiscal_year_id = sqlc.arg(fiscal_year_id) and b.kind <> 'forecast' and b.status in ('approved', 'submitted')
    and (l.period is null or (l.period >= date_trunc('month', sqlc.arg(year_start)::date)::date and l.period <= sqlc.arg(year_end)::date)) group by b.element_id
), gone as (
  select distinct on (b.element_id) b.element_id,
         (select coalesce(sum(budget_line_effective(l.id, l.amount_cents)), 0) from budget_lines l where l.tenant_id = b.tenant_id and l.budget_id = b.id
            and (l.period is null or (l.period >= date_trunc('month', sqlc.arg(year_start)::date)::date and l.period <= sqlc.arg(year_end)::date))) as cents
  from budgets b join elements e on e.id = b.element_id join options o on o.tenant_id = e.tenant_id and o.id = e.state_id and o.category in ('done', 'cancelled')
  where b.fiscal_year_id = sqlc.arg(fiscal_year_id) and b.kind <> 'forecast' and b.status = 'released' and not exists (select 1 from budget n where n.element_id = b.element_id)
  order by b.element_id, b.version desc
), up as (
  select s.element_id as seed, e.id, e.parent_id, 0 as depth,
         exists (select 1 from ext_demand d where d.element_id = e.id) or exists (select 1 from ext_project p where p.element_id = e.id) as is_work
  from (select element_id from cost union select element_id from budget union select element_id from gone) s join elements e on e.id = s.element_id
  union all
  select u.seed, e.id, e.parent_id, u.depth + 1,
         exists (select 1 from ext_demand d where d.element_id = e.id) or exists (select 1 from ext_project p where p.element_id = e.id)
  from up u left join ext_impact x on x.element_id = u.id join elements e on e.id = coalesce(x.request_id, u.parent_id)
  where not u.is_work and u.depth < 30
), root as (
  select distinct on (seed) seed, case when is_work then id else seed end as id from up order by seed, is_work desc, depth
), member as (
  select r.id as root, (select min(w.id::text)::uuid from finance_work(r.id) w(id)) as work from (select distinct id from root) r
)
select m.work::text as work, sum(coalesce(b.approved, 0))::bigint as approved_cents, sum(coalesce(b.returned, 0))::bigint as returned_cents, sum(coalesce(b.pending, 0))::bigint as pending_cents,
       sum(case when b.revised then b.approved else 0 end)::bigint as replaced_cents,
       sum(coalesce(g.cents, 0))::bigint as released_cents,
       sum(coalesce(c.spent, 0))::bigint as spent_cents, sum(coalesce(c.orders, 0))::bigint as orders_cents
from root r join member m on m.root = r.id
left join cost c on c.element_id = r.seed left join budget b on b.element_id = r.seed left join gone g on g.element_id = r.seed
group by m.work having count(c.element_id) + count(b.element_id) > 0;

-- Come si chiama un lavoro: il progetto se c'è, altrimenti la richiesta; chi chiede il budget, la stima e le aree che pagano.
-- name: WorkCards :many
select k.work::text as work, head.id::text as element_id,
       case when head.ok then coalesce(head.ref, '') else '' end::text as element_key, case when head.ok then head.title else '' end::text as element_title,
       (not head.ok)::boolean as restricted, head.is_project::boolean as is_project,
       coalesce(case when ask.ok then ask.ref else '' end, '')::text as budget_key,
       est.low_cents, est.high_cents,
       coalesce((select string_agg(distinct coalesce(u.name, ''), ', ') from finance_work(k.work) w(id)
          join budgets b on b.element_id = w.id and b.fiscal_year_id = sqlc.arg(fiscal_year_id) and b.kind <> 'forecast' and b.status in ('approved', 'submitted')
          join budget_allocations a on a.tenant_id = b.tenant_id and a.id = b.allocation_id
          join org_units u on u.tenant_id = a.tenant_id and u.id = a.org_unit_id), '')::text as areas
from unnest(sqlc.arg(works)::uuid[]) k(work)
cross join lateral (select e.id, e.ref, e.title, exists (select 1 from ext_project p where p.element_id = e.id) as is_project,
    coalesce((e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())), false) as ok
  from finance_work(k.work) w(id) join elements e on e.id = w.id order by 4 desc, e.number limit 1) head
left join lateral (select e.ref, coalesce((e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())), false) as ok
  from finance_work(k.work) w(id) join elements e on e.id = w.id
  order by exists (select 1 from budgets b where b.element_id = e.id and b.fiscal_year_id = sqlc.arg(fiscal_year_id)) desc,
           exists (select 1 from ext_demand d where d.element_id = e.id) desc, e.number limit 1) ask on true
cross join lateral (select coalesce(sum(d.estimate_low_cents), 0)::bigint as low_cents, coalesce(sum(coalesce(d.estimate_high_cents, d.estimate_low_cents)), 0)::bigint as high_cents
  from finance_work(k.work) w(id) join ext_demand d on d.element_id = w.id where d.currency = sqlc.arg(currency)::text) est;

-- Il lavoro a cui appartiene un elemento qualunque (un'attività, un intervento, una richiesta).
-- name: WorkOfElement :one
with recursive up as (
  select e.id, e.parent_id, 0 as depth, exists (select 1 from ext_demand d where d.element_id = e.id) or exists (select 1 from ext_project p where p.element_id = e.id) as is_work
  from elements e where e.id = sqlc.arg(element_id)::uuid
  union all
  select e.id, e.parent_id, u.depth + 1, exists (select 1 from ext_demand d where d.element_id = e.id) or exists (select 1 from ext_project p where p.element_id = e.id)
  from up u left join ext_impact x on x.element_id = u.id join elements e on e.id = coalesce(x.request_id, u.parent_id) where not u.is_work and u.depth < 30
)
select (select min(w.id::text) from finance_work(r.id) w(id))::text as work
from (select case when is_work then id else sqlc.arg(element_id)::uuid end as id from up order by is_work desc, depth limit 1) r;
