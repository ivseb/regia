-- name: LoadNodes :many
select a.id, a.period_id, a.parent_id, a.kind, a.org_unit_id, a.element_id,
       coalesce(u.name, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then nullif(coalesce(e.ref, '') || ' ' || coalesce(e.title, ''), ' ') else sqlc.arg(hidden_label)::text end, a.name, '')::text as label, (not coalesce((e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())), false))::boolean as restricted,
       u.code as unit_code, mg.display_name as manager_name, a.nature, a.funding_source_id, a.cost_category_id, a.end_policy,
       case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then a.note else '' end::text as note, a.archived,
       coalesce((select sum(m.amount_cents) from budget_movements m where m.allocation_id = a.id), 0)::bigint as allocated_cents
from budget_allocations a
left join org_units u on u.tenant_id = a.tenant_id and u.id = a.org_unit_id
left join members mg on mg.tenant_id = u.tenant_id and mg.id = u.manager_id
left join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where a.period_id::text = sqlc.arg(period_id)::text;

-- I budget dei lavori annullati (released) non contano più, ma i lavori restano: ciò che hanno già speso pesa ancora sull'area.
-- share_cents, che li comprende, dice come dividere lo speso tra le aree di uno stesso lavoro.
-- name: NodeLinkedBudgets :many
select b.allocation_id, case when a.kind = 'element' then a.element_id::text else (select min(w.id::text) from finance_work(b.element_id) w(id)) end::text as work,
       coalesce(sum((l.amount_cents
	+ coalesce((select sum(t.amount_cents) from budget_transfers t where t.to_line_id = l.id and t.status = 'approved'), 0)
	- coalesce((select sum(t.amount_cents) from budget_transfers t where t.from_line_id = l.id and t.status = 'approved'), 0))) filter (where b.kind <> 'forecast' and b.status = 'approved'), 0)::bigint as approved_cents,
       coalesce(sum((l.amount_cents
	+ coalesce((select sum(t.amount_cents) from budget_transfers t where t.to_line_id = l.id and t.status = 'approved'), 0)
	- coalesce((select sum(t.amount_cents) from budget_transfers t where t.from_line_id = l.id and t.status = 'approved'), 0))) filter (where b.kind <> 'forecast'), 0)::bigint as share_cents,
       coalesce(sum((l.amount_cents
	+ coalesce((select sum(t.amount_cents) from budget_transfers t where t.to_line_id = l.id and t.status = 'approved'), 0)
	- coalesce((select sum(t.amount_cents) from budget_transfers t where t.from_line_id = l.id and t.status = 'approved'), 0))) filter (where b.kind = 'forecast' and b.status = 'approved'), 0)::bigint as forecast_cents
from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
join budget_allocations a on a.tenant_id = b.tenant_id and a.id = b.allocation_id
where a.period_id = sqlc.arg(period_id) and b.status in ('approved', 'released')
  and (l.period is null or (l.period >= date_trunc('month', sqlc.arg(period_start)::date)::date and l.period <= sqlc.arg(period_end)::date))
group by b.allocation_id, a.kind, a.element_id, b.element_id;

-- I budget in attesa, lavoro per lavoro. replaced_cents è il budget approvato che ne verrebbe sostituito nella stessa area.
-- name: NodePendingBudgets :many
select b.allocation_id, case when a.kind = 'element' then a.element_id::text else (select min(w.id::text) from finance_work(b.element_id) w(id)) end::text as work,
       coalesce(sum(l.amount_cents), 0)::bigint as pending_cents,
       coalesce((select sum(budget_line_effective(k.id, k.amount_cents)) from budgets c join budget_lines k on k.tenant_id = c.tenant_id and k.budget_id = c.id
         where c.element_id = b.element_id and c.allocation_id = b.allocation_id and c.status = 'approved' and c.kind <> 'forecast'
           and (k.period is null or (k.period >= date_trunc('month', sqlc.arg(period_start)::date)::date and k.period <= sqlc.arg(period_end)::date))), 0)::bigint as replaced_cents
from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
join budget_allocations a on a.tenant_id = b.tenant_id and a.id = b.allocation_id
where a.period_id = sqlc.arg(period_id) and b.status = 'submitted' and b.kind <> 'forecast'
  and (l.period is null or (l.period >= date_trunc('month', sqlc.arg(period_start)::date)::date and l.period <= sqlc.arg(period_end)::date))
group by b.allocation_id, a.kind, a.element_id, b.element_id;

-- Speso e ordini ancora da fatturare dei nodi di una richiesta o di un progetto: contano la sua famiglia.
-- name: ElementNodeSpent :many
select a.id as node, a.element_id::text as work, coalesce(sum(r.amount_base_cents) filter (where r.kind = 'actual'), 0)::bigint as spent_cents,
       coalesce(sum(r.amount_base_cents) filter (where r.kind = 'committed'), 0)::bigint as orders_cents
from budget_allocations a
join lateral finance_family(a.element_id) f(id) on true
join cost_rollups r on r.element_id = f.id and r.period >= date_trunc('month', sqlc.arg(period_start)::date)::date and r.period <= sqlc.arg(period_end)::date
where a.period_id = sqlc.arg(period_id) and a.kind = 'element' group by a.id, a.element_id;

-- Speso e ordini dei lavori che attingono da un'area. La richiesta e il suo progetto sono un lavoro solo (finance_work),
-- con il nome del primo id: ogni costo si conta una volta, e mai se sta già nel nodo di una richiesta o di un progetto.
-- name: AreaWorkSpent :many
with works as (
  select distinct (select min(w.id::text)::uuid from finance_work(b.element_id) w(id)) as work
  from budget_allocations a
  join budgets b on b.tenant_id = a.tenant_id and b.allocation_id = a.id and b.status in ('approved', 'released') and b.kind <> 'forecast'
  where a.period_id = sqlc.arg(period_id) and a.kind <> 'element'
), family as (
  select distinct on (f.id) w.work, f.id as element_id
  from works w join lateral finance_work(w.work) m(id) on true join lateral finance_family(m.id) f(id) on true
  where not exists (select 1 from budget_allocations a join lateral finance_family(a.element_id) o(id) on true
    where a.period_id = sqlc.arg(period_id) and a.kind = 'element' and o.id = f.id)
  order by f.id, (f.id = m.id) desc, w.work
)
select f.work::text as work, coalesce(sum(r.amount_base_cents) filter (where r.kind = 'actual'), 0)::bigint as spent_cents,
       coalesce(sum(r.amount_base_cents) filter (where r.kind = 'committed'), 0)::bigint as orders_cents
from family f
join cost_rollups r on r.element_id = f.element_id and r.period >= date_trunc('month', sqlc.arg(period_start)::date)::date and r.period <= sqlc.arg(period_end)::date
group by f.work;

-- name: ManagedOrgUnits :many
select managed_org_units(sqlc.arg(member_id)::uuid)::text as org_unit_id;

-- name: NodeBudgets :many
select b.allocation_id, b.id, b.kind, b.version, b.status,
       coalesce((select sum((l.amount_cents
	+ coalesce((select sum(t.amount_cents) from budget_transfers t where t.to_line_id = l.id and t.status = 'approved'), 0)
	- coalesce((select sum(t.amount_cents) from budget_transfers t where t.from_line_id = l.id and t.status = 'approved'), 0))) from budget_lines l where l.budget_id = b.id
                 and (l.period is null or (l.period >= date_trunc('month', sqlc.arg(period_start)::date)::date and l.period <= sqlc.arg(period_end)::date))), 0)::bigint as total_cents,
       case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then coalesce(e.ref, '') else '' end::text as element_key, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then coalesce(e.title, '') else '' end::text as element_title, (not coalesce((e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())), false))::boolean as restricted
from budgets b
left join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id
left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where b.allocation_id in (select id from budget_allocations where period_id = sqlc.arg(period_id)) and b.status not in ('superseded', 'released')
order by b.version;

-- name: AllocationPeriodID :one
select period_id from budget_allocations where id::text = $1;

-- Le unità dell'organigramma con quella che hanno sopra: serve a sapere sotto quale area va una nuova.
-- name: OrgUnitParents :many
select id::text as id, coalesce(parent_id::text, '')::text as parent_id from org_units where not archived;

-- Chi guida le unità di un gruppo di nodi, per avvisarlo del budget ricevuto.
-- name: AllocationManagers :many
select a.id::text as id, u.name as unit, coalesce(m.id::text, '')::text as member_id, coalesce(m.display_name, '')::text as member
from budget_allocations a
join org_units u on u.tenant_id = a.tenant_id and u.id = a.org_unit_id
left join members m on m.tenant_id = u.tenant_id and m.id = u.manager_id and m.status = 'active'
where a.id = any(sqlc.arg(ids)::uuid[])
order by array_position(sqlc.arg(ids)::uuid[], a.id);
