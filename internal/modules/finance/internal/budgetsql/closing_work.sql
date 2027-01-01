-- Che cosa succede ai soldi di un lavoro che si annulla o finisce, detto prima di farlo.

-- Quanto tornerebbe libero, con lo stesso conto di budget_return_unused. Un lavoro annullato lascia solo i suoi budget; se con
-- questo passaggio tutto il lavoro è finito, o appena lo sarà, li lasciano tutti. Chi manca alla fine si nomina solo a chi lo vede.
-- name: MoneyLeftByClosing :one
with work as (
  select w.id, coalesce(o.category, '') as cat,
         case when e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()) then e.ref end as ref
  from finance_work(sqlc.arg(element_id)::uuid) w(id)
  join elements e on e.id = w.id and e.deleted_at is null
  left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
),
rest as (
  select count(*) filter (where cat not in ('done', 'cancelled')) as open, coalesce(bool_or(cat = 'done'), false) as finished
  from work where id <> sqlc.arg(element_id)::uuid
),
ln as (
  select b.element_id = sqlc.arg(element_id)::uuid or not sqlc.arg(cancelled)::boolean or (rest.open = 0 and rest.finished) as leaves,
         case when pr.id is null or not (l.period is null or (l.period >= date_trunc('month', pr.start_date)::date and l.period <= pr.end_date))
              then f.id else pr.id end as grp,
         budget_line_effective(l.id, l.amount_cents) as cents
  from rest cross join work w join budgets b on b.element_id = w.id and b.status = 'approved' and b.kind <> 'forecast' and b.settled_at is null
  join fiscal_years f on f.tenant_id = b.tenant_id and f.id = b.fiscal_year_id and f.status <> 'closed'
  join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
  left join budget_allocations a on a.tenant_id = b.tenant_id and a.id = b.allocation_id
  left join budget_periods pr on pr.tenant_id = a.tenant_id and pr.id = a.period_id
  where pr.status is distinct from 'closed'
),
grps as (
  select g.grp, coalesce(pr.start_date, f.start_date) as from_date, coalesce(pr.end_date, f.end_date) as to_date, pr.id is not null as is_period,
         g.leaving, g.staying
  from (select grp, coalesce(sum(cents) filter (where leaves), 0) as leaving, coalesce(sum(cents) filter (where not leaves), 0) as staying from ln group by 1) g
  left join budget_periods pr on pr.id = g.grp left join fiscal_years f on f.id = g.grp
),
used as (
  select x.grp, sum(x.cents) as cents from (
    select (select g.grp from grps g where r.period >= date_trunc('month', g.from_date)::date and r.period <= g.to_date order by g.is_period desc limit 1) as grp,
           r.amount_base_cents as cents
    from cost_rollups r where r.element_id in (select fam.id from work w cross join lateral finance_family(w.id) fam(id))
  ) x where x.grp is not null group by 1
)
select coalesce((select sum(greatest(g.leaving - greatest(coalesce(u.cents, 0) - g.staying, 0), 0)) from grps g left join used u on u.grp = g.grp), 0)::bigint as cents,
       (select rest.open from rest)::bigint as still_open,
       coalesce((select array_agg(w.ref order by w.ref) from work w where w.id <> sqlc.arg(element_id)::uuid and w.cat not in ('done', 'cancelled') and w.ref is not null), '{}')::text[] as open_keys;

-- Le decisioni sui soldi che si ritirano con il lavoro annullato: il budget presentato e gli spostamenti in attesa.
-- name: PendingMoneyDecisions :one
select coalesce((select sum((select sum(l.amount_cents) from budget_lines l where l.tenant_id = b.tenant_id and l.budget_id = b.id))
          from budgets b where b.element_id = sqlc.arg(element_id)::uuid and b.status = 'submitted' and b.approval_request_id is not null), 0)::bigint as budget_cents,
       coalesce((select sum(t.amount_cents) from budget_transfers t where t.status = 'pending' and t.approval_request_id is not null and exists (
          select 1 from budget_lines l join budgets b on b.tenant_id = l.tenant_id and b.id = l.budget_id
          where l.tenant_id = t.tenant_id and l.id in (t.from_line_id, t.to_line_id) and b.element_id = sqlc.arg(element_id)::uuid)), 0)::bigint as transfer_cents;

-- Quanto resta fermo sulle richieste di un progetto che si annulla: le richieste di cui portava i soldi, ancora aperte e senza
-- altri progetti in lavorazione.
-- name: MoneyHeldByRequests :one
with req as (
  select e.id, case when e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) then e.ref end as ref
  from project_requests r join elements e on e.tenant_id = r.tenant_id and e.id = r.request_id and e.deleted_at is null
  join options o on o.tenant_id = e.tenant_id and o.id = e.state_id and o.category not in ('done', 'cancelled')
  where r.project_id = $1 and r.carries_request_scope
    and not exists (select 1 from project_requests x join elements p on p.tenant_id = x.tenant_id and p.id = x.project_id and p.deleted_at is null
      left join options po on po.tenant_id = p.tenant_id and po.id = p.state_id
      where x.tenant_id = r.tenant_id and x.request_id = r.request_id and x.project_id <> r.project_id and coalesce(po.category, '') not in ('done', 'cancelled'))
), money as (
  select req.ref, sum(budget_line_effective(l.id, l.amount_cents)) as cents
  from req join budgets b on b.element_id = req.id and b.status = 'approved' and b.kind <> 'forecast' and b.settled_at is null
  join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id group by req.id, req.ref
)
select coalesce(sum(cents), 0)::bigint as cents, coalesce(array_agg(ref order by ref) filter (where cents > 0 and ref is not null), '{}')::text[] as refs from money;
