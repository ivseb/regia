-- name: ActiveChildNames :many
select name from org_units where parent_id = sqlc.arg(id)::uuid and not archived order by lower(name);

-- Il lavoro aperto dell'unità: gli elementi di cui risponde e le richieste che ha fatto.
-- name: UnitOpenWork :one
select count(*) from elements e
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.deleted_at is null and not e.is_draft and coalesce(o.category, '') not in ('done', 'cancelled')
  and (e.unit_id = sqlc.arg(id)::uuid or exists (select 1 from ext_demand d where d.tenant_id = e.tenant_id and d.element_id = e.id and d.requesting_unit_id = sqlc.arg(id)::uuid));

-- I soldi dell'unità nei periodi non chiusi.
-- name: UnitOpenBudgets :many
select p.name as period, sum(m.amount_cents)::bigint as amount_cents from budget_allocations a
join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id and p.status <> 'closed'
join budget_movements m on m.tenant_id = a.tenant_id and m.allocation_id = a.id
where a.org_unit_id = sqlc.arg(id)::uuid and not a.archived
group by p.id, p.name, p.start_date having sum(m.amount_cents) <> 0 order by p.start_date;
