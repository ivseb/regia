-- name: DemandEstimate :one
select estimate_low_cents, estimate_high_cents, currency from ext_demand where element_id = $1;

-- name: TotalsBudgets :many
select b.id::text as id, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then e.ref else '' end::text as element_key,
       (not coalesce((e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())), false))::boolean as restricted,
       f.name as fiscal_year, b.kind, b.version, b.status,
       (coalesce((select sum(l.amount_cents) from budget_lines l where l.budget_id = b.id), 0)
         + coalesce((select sum(t.amount_cents) from budget_transfers t join budget_lines l on l.tenant_id = t.tenant_id and l.id = t.to_line_id
                     where l.budget_id = b.id and t.status = 'approved'), 0)
         - coalesce((select sum(t.amount_cents) from budget_transfers t join budget_lines l on l.tenant_id = t.tenant_id and l.id = t.from_line_id
                     where l.budget_id = b.id and t.status = 'approved'), 0))::bigint as total_cents
from budgets b join fiscal_years f on f.tenant_id = b.tenant_id and f.id = b.fiscal_year_id
join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where b.element_id = any(sqlc.arg(ids)::uuid[]) and b.status <> 'superseded'
order by f.start_date, b.element_id = sqlc.arg(first)::uuid desc, e.number, b.kind = 'forecast', b.version;

-- name: TotalsByCategory :many
with cats as (
	select r.cost_category_id, sum(r.amount_base_cents) filter (where r.kind = 'actual') as actual,
	       sum(r.amount_base_cents) filter (where r.kind = 'committed') as committed, 0::bigint as budget
	from cost_rollups r where r.element_id in (select f.id from unnest(sqlc.arg(ids)::uuid[]) h, finance_family(h) f)
	group by 1
	union all
	select l.cost_category_id, 0, 0, sum(l.amount_cents)
	from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
	where b.element_id = any(sqlc.arg(ids)::uuid[]) and b.status = 'approved' and b.kind <> 'forecast'
	group by 1
)
select c.id::text as cost_category_id, c.name as category, c.nature, coalesce(sum(x.budget), 0)::bigint as budget_cents, coalesce(sum(x.actual), 0)::bigint as actual_cents, coalesce(sum(x.committed), 0)::bigint as committed_cents
from cats x join cost_categories c on c.tenant_id = app_tenant() and c.id = x.cost_category_id
group by c.id, c.name, c.nature
having coalesce(sum(x.budget), 0) <> 0 or coalesce(sum(x.actual), 0) <> 0 or coalesce(sum(x.committed), 0) <> 0
order by c.nature, c.name;

-- name: TotalsCapex :one
select coalesce(sum(capitalizable_base_cents), 0)::bigint from cost_rollups
where element_id in (select f.id from unnest(sqlc.arg(ids)::uuid[]) h, finance_family(h) f) and kind = 'actual';

-- name: TotalsByMonth :many
select period, coalesce(sum(amount_base_cents) filter (where kind = 'actual'), 0)::bigint as actual_cents,
	coalesce(sum(amount_base_cents) filter (where kind = 'committed'), 0)::bigint as committed_cents
from cost_rollups where element_id in (select f.id from unnest(sqlc.arg(ids)::uuid[]) h, finance_family(h) f) group by period order by period;

-- name: ProjectEarnedValue :one
-- La fotografia più recente si sceglie con il join semplice: sqlc riconosce come nulli i valori
-- di un left join, non quelli di un join laterale.
select p.ev_enabled, s.bac_cents, s.ev_cents, s.ac_cents
from ext_project p
left join ev_snapshots s on s.tenant_id = p.tenant_id and s.element_id = p.element_id
  and s.period_end = (select max(l.period_end) from ev_snapshots l where l.tenant_id = p.tenant_id and l.element_id = p.element_id)
where p.element_id = $1;
