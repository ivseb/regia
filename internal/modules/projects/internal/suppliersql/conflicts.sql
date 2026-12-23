-- name: Conflicts :many
select w.element_id::text, ap.id::text, ap.title as application, o.element_id::text, oe.ref::text as ref, oe.title,
       op.id::text, op.ref::text as project_ref, op.title as project_title, oe.start_at, oe.due_at, xa.owner_team_id
from ext_work_package w
join elements we on we.tenant_id = w.tenant_id and we.id = w.element_id and we.deleted_at is null and (we.confidential_root_id is null or conf_viewer_ok(we.confidential_root_id))
left join options wo on wo.tenant_id = we.tenant_id and wo.id = we.state_id
join elements ap on ap.tenant_id = w.tenant_id and ap.id = w.application_id and ap.deleted_at is null and (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id))
left join ext_application xa on xa.tenant_id = ap.tenant_id and xa.element_id = ap.id
join ext_work_package o on o.tenant_id = w.tenant_id and o.application_id = w.application_id and o.project_id <> w.project_id
join elements oe on oe.tenant_id = o.tenant_id and oe.id = o.element_id and oe.deleted_at is null and (oe.confidential_root_id is null or conf_viewer_ok(oe.confidential_root_id))
left join options oo on oo.tenant_id = oe.tenant_id and oo.id = oe.state_id
join spaces os on os.tenant_id = oe.tenant_id and os.id = oe.space_id
join elements op on op.tenant_id = o.tenant_id and op.id = o.project_id and op.deleted_at is null and (op.confidential_root_id is null or conf_viewer_ok(op.confidential_root_id))
left join options opo on opo.tenant_id = op.tenant_id and opo.id = op.state_id
join spaces ops on ops.tenant_id = op.tenant_id and ops.id = op.space_id
where w.project_id = any(sqlc.arg(project_ids)::uuid[])
  and coalesce(wo.category, '') not in ('done', 'cancelled')
  and coalesce(oo.category, '') not in ('done', 'cancelled')
  and coalesce(opo.category, '') not in ('done', 'cancelled')
  and we.start_at is not null and we.due_at is not null and oe.start_at is not null and oe.due_at is not null
  and we.start_at <= oe.due_at and oe.start_at <= we.due_at
order by oe.due_at, oe.number;

-- name: AddConflict :execrows
insert into plan_conflicts (tenant_id, work_package_a, work_package_b, application_id)
values (app_tenant(), $1, $2, $3) on conflict do nothing;

-- name: ProjectKey :one
select e.ref::text from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = $1;

-- name: ConflictEnd :one
select to_char(least(a.due_at, b.due_at), 'DD/MM/YYYY') from elements a, elements b where (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id)) and a.id = sqlc.arg(first_id) and b.id = sqlc.arg(second_id);

-- name: ConflictManagers :many
select manager_id::text from org_units where id = $1 and manager_id is not null
union select member_id::text from unit_members where unit_id = $1;

-- name: RecordedConflicts :many
select work_package_a::text, work_package_b::text from plan_conflicts
where work_package_a in (select element_id from ext_work_package where project_id = $1)
   or work_package_b in (select element_id from ext_work_package where project_id = $1);

-- name: RemoveConflict :exec
delete from plan_conflicts where work_package_a = $1 and work_package_b = $2;
