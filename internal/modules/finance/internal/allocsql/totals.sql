-- name: TotalsBudgets :many
-- owner_ids ed element_ids vanno in coppia: a chi si sommano i numeri (la richiesta o il progetto) e un elemento che gli appartiene.
with scope as (
	select distinct s.owner_id, s.element_id from unnest(sqlc.arg(owner_ids)::uuid[], sqlc.arg(element_ids)::uuid[]) as s(owner_id, element_id)
)
select sc.owner_id::text as owner_id, b.id::text as id, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then e.ref else '' end::text as element_key,
       (not coalesce((e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())), false))::boolean as restricted,
       f.name as fiscal_year, b.kind, b.version, b.status,
       coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budget_lines l where l.tenant_id = b.tenant_id and l.budget_id = b.id), 0)::bigint as total_cents,
       coalesce((select sum(l.returned_cents) from budget_lines l where l.tenant_id = b.tenant_id and l.budget_id = b.id), 0)::bigint as returned_cents
from scope sc join budgets b on b.element_id = sc.element_id join fiscal_years f on f.tenant_id = b.tenant_id and f.id = b.fiscal_year_id
join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where b.status not in ('superseded', 'released')
order by f.start_date, b.element_id = sc.owner_id desc, e.number, b.kind = 'forecast', b.version;

-- name: TotalsReleased :many
-- Il budget che aveva un lavoro annullato, se non ne è stato approvato un altro: serve a dire se ciò che ha speso ci stava.
select sc.owner_id::text as owner_id, sum(x.cents)::bigint as cents
from (select distinct s.owner_id, s.element_id from unnest(sqlc.arg(owner_ids)::uuid[], sqlc.arg(element_ids)::uuid[]) as s(owner_id, element_id)) sc
join elements h on h.id = sc.owner_id join options o on o.tenant_id = h.tenant_id and o.id = h.state_id and o.category in ('done', 'cancelled')
cross join lateral (select distinct on (b.fiscal_year_id) b.id,
    (select coalesce(sum(budget_line_effective(l.id, l.amount_cents)), 0) from budget_lines l where l.tenant_id = b.tenant_id and l.budget_id = b.id) as cents
  from budgets b where b.element_id = sc.element_id and b.status = 'released' and b.kind <> 'forecast'
    and not exists (select 1 from budgets n where n.element_id = b.element_id and n.fiscal_year_id = b.fiscal_year_id and n.status = 'approved' and n.kind <> 'forecast')
  order by b.fiscal_year_id, b.version desc) x
group by sc.owner_id;

-- name: TotalsByCategory :many
with scope as (
	select distinct s.owner_id, s.element_id from unnest(sqlc.arg(owner_ids)::uuid[], sqlc.arg(element_ids)::uuid[]) as s(owner_id, element_id)
), family as (
	select distinct sc.owner_id, finance_family(sc.element_id)::uuid as id from scope sc
), cats as (
	select f.owner_id, r.cost_category_id, sum(r.amount_base_cents) filter (where r.kind = 'actual') as actual,
	       sum(r.amount_base_cents) filter (where r.kind = 'committed') as committed, 0::bigint as budget
	from family f join cost_rollups r on r.element_id = f.id
	group by 1, 2
	union all
	select sc.owner_id, l.cost_category_id, 0, 0, sum(budget_line_effective(l.id, l.amount_cents))
	from scope sc join budgets b on b.element_id = sc.element_id join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
	where b.status = 'approved' and b.kind <> 'forecast'
	group by 1, 2
)
select x.owner_id::text as owner_id, c.id::text as cost_category_id, c.name as category, c.nature, coalesce(sum(x.budget), 0)::bigint as budget_cents, coalesce(sum(x.actual), 0)::bigint as actual_cents, coalesce(sum(x.committed), 0)::bigint as committed_cents
from cats x join cost_categories c on c.tenant_id = app_tenant() and c.id = x.cost_category_id
group by x.owner_id, c.id, c.name, c.nature
having coalesce(sum(x.budget), 0) <> 0 or coalesce(sum(x.actual), 0) <> 0 or coalesce(sum(x.committed), 0) <> 0
order by c.nature, c.name;


-- name: TotalsByMonth :many
with scope as (
	select distinct s.owner_id, s.element_id from unnest(sqlc.arg(owner_ids)::uuid[], sqlc.arg(element_ids)::uuid[]) as s(owner_id, element_id)
), family as (
	select distinct sc.owner_id, finance_family(sc.element_id)::uuid as id from scope sc
)
select f.owner_id::text as owner_id, r.period, coalesce(sum(r.amount_base_cents) filter (where r.kind = 'actual'), 0)::bigint as actual_cents,
	coalesce(sum(r.amount_base_cents) filter (where r.kind = 'committed'), 0)::bigint as committed_cents,
	coalesce(sum(r.capitalizable_base_cents) filter (where r.kind = 'actual'), 0)::bigint as capex_cents
from family f join cost_rollups r on r.element_id = f.id group by f.owner_id, r.period order by r.period;

-- name: ProjectsEarnedValue :many
-- La fotografia più recente si sceglie con il join semplice: sqlc riconosce come nulli i valori
-- di un left join, non quelli di un join laterale.
select p.element_id::text as project_id, p.ev_enabled, s.bac_cents, s.ev_cents, s.ac_cents
from ext_project p
left join ev_snapshots s on s.tenant_id = p.tenant_id and s.element_id = p.element_id
  and s.period_end = (select max(l.period_end) from ev_snapshots l where l.tenant_id = p.tenant_id and l.element_id = p.element_id)
where p.element_id = any(sqlc.arg(project_ids)::uuid[]);
