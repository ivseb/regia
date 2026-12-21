-- name: PlanItems :many
with my_teams as (
	select tm.unit_id from unit_members tm join org_units t on t.tenant_id = tm.tenant_id and t.id = tm.unit_id and t.kind = 'team' and not t.archived
	where tm.member_id = sqlc.arg(member_id)::uuid
	union select id from org_units where kind = 'team' and manager_id = sqlc.arg(member_id)::uuid and not archived),
items as (
	select w.element_id as id, w.project_id from ext_work_package w
	where w.team_id in (select mt.unit_id from my_teams mt)
	union
	select a.element_id, a.project_id from ext_plan_activity a
	join ext_work_package w on w.tenant_id = a.tenant_id and w.element_id = a.work_package_id
	where w.team_id in (select mt.unit_id from my_teams mt)
	union
	select w.element_id, w.project_id from ext_work_package w join elements x on x.tenant_id = w.tenant_id and x.id = w.element_id
	where x.assignee_id = sqlc.arg(member_id)::uuid
	union
	select a.element_id, a.project_id from ext_plan_activity a join elements x on x.tenant_id = a.tenant_id and x.id = a.element_id
	where x.assignee_id = sqlc.arg(member_id)::uuid)
select e.id::text as id, coalesce(e.ref, '') as key, e.title, t.key as type, coalesce(o.name, '') as state,
       coalesce(p.ref, '') as project, p.title as project_title, (e.assignee_id is not distinct from sqlc.arg(member_id)::uuid) as assigned
from items i
join elements e on e.tenant_id = app_tenant() and e.id = i.id and e.deleted_at is null and not e.is_draft
     and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join elements p on p.tenant_id = e.tenant_id and p.id = i.project_id and p.deleted_at is null
     and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
join spaces ps on ps.tenant_id = p.tenant_id and ps.id = p.space_id
left join options po on po.tenant_id = p.tenant_id and po.id = p.state_id
where coalesce(o.category, '') not in ('done', 'cancelled') and coalesce(po.category, '') not in ('done', 'cancelled')
order by (e.assignee_id is not distinct from sqlc.arg(member_id)::uuid) desc, (coalesce(o.category, '') = 'in_progress') desc,
         ps.key, p.number, t.key = 'plan_activity', e.number
limit 60;

-- name: OnPlanTeam :one
with my_teams as (
	select tm.unit_id from unit_members tm join org_units t on t.tenant_id = tm.tenant_id and t.id = tm.unit_id and t.kind = 'team' and not t.archived
	where tm.member_id = sqlc.arg(member_id)::uuid
	union select id from org_units where kind = 'team' and manager_id = sqlc.arg(member_id)::uuid and not archived)
select coalesce(exists (select 1 from ext_work_package w where w.element_id = sqlc.arg(element_id)::uuid and w.team_id in (select mt.unit_id from my_teams mt))
    or exists (select 1 from ext_plan_activity a join ext_work_package w on w.tenant_id = a.tenant_id and w.element_id = a.work_package_id
               where a.element_id = sqlc.arg(element_id)::uuid and w.team_id in (select mt.unit_id from my_teams mt)), false)::bool as on_team;
