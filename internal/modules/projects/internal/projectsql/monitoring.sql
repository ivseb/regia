-- name: MissingRoles :many
select r.key, r.name from project_roles pr
join roles r on r.tenant_id = pr.tenant_id and r.id = pr.role_id
where pr.required and not exists (select 1 from role_assignments sh where sh.element_id = $1 and sh.role_id = pr.role_id)
order by pr.ordinal;

-- name: OpenChanges :one
select count(*) from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = $2
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.parent_id = $1 and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and coalesce(o.category, '') not in ('done', 'cancelled');

-- name: Risks :many
select distinct on (k.id) k.id::text, k.ref, k.title, coalesce(o.name, '')::text state, v.ref via,
  (v.id = (@scope::uuid[])[1] and coalesce(rel.created_by = sqlc.narg(member_id)::uuid, false))::boolean own_link
from relations rel
join elements k on k.tenant_id = rel.tenant_id and k.deleted_at is null and (k.confidential_root_id is null or conf_viewer_ok(k.confidential_root_id))
  and k.id = case when rel.source_id = any(@scope::uuid[]) then rel.target_id else rel.source_id end
join elements v on v.tenant_id = rel.tenant_id and v.id = case when rel.source_id = any(@scope::uuid[]) then rel.source_id else rel.target_id end
join element_types t on t.tenant_id = k.tenant_id and t.id = k.type_id and t.key = 'risk'
join spaces s on s.tenant_id = k.tenant_id and s.id = k.space_id
left join options o on o.tenant_id = k.tenant_id and o.id = k.state_id
where (rel.source_id = any(@scope::uuid[]) or rel.target_id = any(@scope::uuid[]))
  and coalesce(o.category, '') not in ('done', 'cancelled')
order by k.id, (v.id = (@scope::uuid[])[1]) desc limit 20;

-- name: BlockingDefects :one
select count(*)::int from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'bug'
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join options po on po.tenant_id = e.tenant_id and po.id::text = e.fields->>'priorita'
where e.deleted_at is null and not e.is_draft and coalesce(o.category, '') not in ('done', 'cancelled')
  and test_defect_severity(po.name) = 'critical'
  and (e.parent_id::text = any(@epics::text[]) or e.parent_id in (select c.id from elements c where c.parent_id::text = any(@epics::text[])));

-- name: QualityThreshold :one
select coalesce((select quality_blockers_max from project_settings), 0)::int;

-- name: SetQualityThreshold :exec
insert into project_settings (tenant_id, quality_blockers_max, updated_by) values (app_tenant(), $1, nullif(@actor::text, '')::uuid)
on conflict (tenant_id) do update set quality_blockers_max = $1, updated_at = now(), updated_by = nullif(@actor::text, '')::uuid;

-- name: OpenConditions :many
select c.id::text, c.text, o.display_name, c.due_date, coalesce(c.due_date < current_date, false)::boolean late,
       e.id::text request_id, e.ref, e.title
from approval_conditions c
join approval_requests rq on rq.tenant_id = c.tenant_id and rq.id = c.request_id
join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join members o on o.tenant_id = c.tenant_id and o.id = c.owner_id
where c.status = 'open' and rq.status not in ('cancelled', 'withdrawn')
  and e.id = any($1::uuid[]) and e.deleted_at is null
  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
order by rq.requested_at, c.ordinal;

-- name: ClosedGate :one
with mine as (
    select coalesce(w.phase_id, aw.phase_id, m.phase_id) phase_id
    from elements e
    left join ext_work_package w on w.tenant_id = e.tenant_id and w.element_id = e.id
    left join ext_plan_activity a on a.tenant_id = e.tenant_id and a.element_id = e.id
    left join ext_work_package aw on aw.tenant_id = a.tenant_id and aw.element_id = a.work_package_id
    left join ext_milestone m on m.tenant_id = e.tenant_id and m.element_id = e.id
    where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = $1)
select prev.name, prev.gate_status, pt.key, pe.ref from mine
join plan_phases ph on ph.id = mine.phase_id
join plan_phases prev on prev.tenant_id = ph.tenant_id and prev.project_id = ph.project_id and prev.ordinal < ph.ordinal
-- Il progetto (o la richiesta) del piano serve solo per il rimedio: se chi guarda non lo vede, il
-- cancello ferma lo stesso la voce.
left join elements pe on pe.tenant_id = ph.tenant_id and pe.id = ph.project_id
left join element_types pt on pt.tenant_id = pe.tenant_id and pt.id = pe.type_id
left join spaces sp on sp.tenant_id = pe.tenant_id and sp.id = pe.space_id
where prev.gate_enabled and prev.gate_status <> 'approved'
order by prev.ordinal limit 1;

-- name: SetTolerance :execrows
update ext_project set tolerance_days = $2, tolerance_budget_pct = $3 where element_id = $1;

-- name: InitTolerance :exec
insert into ext_project (tenant_id, element_id, tolerance_days, tolerance_budget_pct)
values (app_tenant(), $1, $2, $3);

-- name: Workflow :one
select definition from process_versions where id = $1;
