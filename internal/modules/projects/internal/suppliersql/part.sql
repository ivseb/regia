-- name: Parts :many
select e.id::text, e.ref::text as ref, e.title, coalesce(o.name, '') as state, coalesce(o.category, ''), t.name as team,
       coalesce(w.estimate_cost_cents, x.estimate_cost_cents), (w.estimate_cost_cents is null and x.estimate_cost_cents is not null)::boolean as estimate_from_area,
       w.budget_cents,
       coalesce((select sum(r.amount_base_cents) filter (where r.kind = 'actual') from cost_rollups r
                 where r.element_id in (select f.id from finance_family(e.id) f)
                    or (w.impact_id is not null and r.element_id in (select f.id from finance_family(w.impact_id) f))), 0)::bigint as actual_cents,
       coalesce((select sum(r.amount_base_cents) filter (where r.kind = 'committed') from cost_rollups r
                 where r.element_id in (select f.id from finance_family(e.id) f)
                    or (w.impact_id is not null and r.element_id in (select f.id from finance_family(w.impact_id) f))), 0)::bigint as committed_cents,
       (select count(*) from elements m join element_types mt on mt.tenant_id = m.tenant_id and mt.id = m.type_id and mt.key = sqlc.arg(milestone)
         where m.parent_id = e.id and m.deleted_at is null)::int as milestones,
       coalesce(impact_priority(coalesce(w.impact_id, w.restart_impact_id)), null) as priority
from ext_work_package w
join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join org_units t on t.tenant_id = w.tenant_id and t.id = w.team_id
left join ext_impact x on x.tenant_id = w.tenant_id and x.element_id = coalesce(w.impact_id, w.restart_impact_id)
where w.project_id = sqlc.arg(project_id) and coalesce(o.category, '') <> 'cancelled' and (sqlc.arg(only_id) = '' or e.id::text = sqlc.arg(only_id))
order by e.number;

-- name: BusinessPriority :one
select coalesce(impact_priority(coalesce(w.impact_id, w.restart_impact_id)), null) as priority from ext_work_package w where w.element_id = $1;

-- name: PartRoles :many
select r.key::text as key, r.name, coalesce(array_agg(coalesce(m.display_name, g.name) order by coalesce(m.display_name, g.name))
         filter (where sh.element_id is not null), '{}') as holders
from roles r
left join role_assignments sh on sh.tenant_id = r.tenant_id and sh.role_id = r.id and sh.element_id = $1
left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
where r.key = any($2)
group by r.key, r.name order by r.name;

-- Comprende ciò che è promesso per gli anni dopo: il lavoro è approvato per intero, anche se quei soldi arrivano più avanti.
-- name: Approved :one
select coalesce((sum(budget_line_effective(l.id, l.amount_cents)) + coalesce((select sum(o.amount_cents) from open_budget_promises o where o.element_id = $1
    or o.element_id in (select request_id from project_requests where project_id = $1 and carries_request_scope)), 0))::bigint,null) as approved from budgets b
join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
where b.status = 'approved' and b.kind <> 'forecast'
  and (b.element_id = $1 or b.element_id in (select request_id from project_requests where project_id = $1 and carries_request_scope));

-- name: Others :one
select coalesce(sum(w.budget_cents), 0)::bigint from ext_work_package w
join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where w.project_id = $1 and w.element_id <> $2 and coalesce(o.category, '') <> 'cancelled';

-- name: SetPartMoney :exec
update ext_work_package set
estimate_cost_cents = case when sqlc.arg(clear_estimate) then null else coalesce(sqlc.narg(estimate), estimate_cost_cents) end,
budget_cents = case when sqlc.arg(clear_budget) then null else coalesce(sqlc.narg(budget), budget_cents) end
where element_id = sqlc.arg(element_id);

-- name: PartsToAccept :one
select count(*) from ext_work_package w
join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where w.project_id = $1 and coalesce(o.category, '') not in ('in_progress', 'done', 'cancelled');
