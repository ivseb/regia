-- name: EpicProgressRows :many
select ep.id::text as id, coalesce(eo.category, '') as category,
       count(c.id) filter (where co.category = 'done')::int as done,
       count(c.id) filter (where coalesce(co.category, '') <> 'cancelled')::int as total
from elements ep
left join options eo on eo.tenant_id = ep.tenant_id and eo.id = ep.state_id
left join elements c on c.tenant_id = ep.tenant_id and c.parent_id = ep.id and c.deleted_at is null and (c.confidential_root_id is null or conf_viewer_ok(c.confidential_root_id))
left join options co on co.tenant_id = c.tenant_id and co.id = c.state_id
where ep.id = any(sqlc.arg(epic_ids)::uuid[]) and ep.deleted_at is null and (ep.confidential_root_id is null or conf_viewer_ok(ep.confidential_root_id))
group by ep.id, eo.category;

-- name: ImpactEpics :many
select ep.id from elements ep join element_types t on t.tenant_id = ep.tenant_id and t.id = ep.type_id and t.key = 'epic'
where ep.parent_id = sqlc.arg(impact_id)::uuid and ep.deleted_at is null and (ep.confidential_root_id is null or conf_viewer_ok(ep.confidential_root_id));

-- name: RequestEpics :many
select ep.id from delivery_impacts x
join elements ep on ep.tenant_id = x.tenant_id and ep.parent_id = x.element_id and ep.deleted_at is null and (ep.confidential_root_id is null or conf_viewer_ok(ep.confidential_root_id))
join element_types t on t.tenant_id = ep.tenant_id and t.id = ep.type_id and t.key = 'epic'
where x.request_id = sqlc.arg(request_id);

-- name: WorkPackageEpics :many
select w.id::text as work_package_id, ep.id::text as epic_id from unnest(sqlc.arg(work_package_ids)::uuid[]) as w(id)
left join ext_work_package x on x.element_id = w.id
join elements ep on ep.parent_id = any(array[w.id, x.impact_id])
join element_types t on t.tenant_id = ep.tenant_id and t.id = ep.type_id and t.key = 'epic'
where ep.deleted_at is null and (ep.confidential_root_id is null or conf_viewer_ok(ep.confidential_root_id))
order by ep.created_at;

-- name: EpicKeys :many
select e.ref::text from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = any(sqlc.arg(ids)::uuid[]) order by s.key, e.number;

-- name: RequestImpactsWithTeam :many
select x.element_id from delivery_impacts x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.request_id = sqlc.arg(request_id) and x.team_id is not null and coalesce(o.category, '') <> 'cancelled'
order by e.number;

-- name: ImpactEpicSource :one
select e.title, r.ref::text as request_key, r.title as request_title, ap.title as application, x.technical_note, x.team_id, t.name as team, t.manager_id as lead,
       x.estimate_effort_days, x.estimate_cost_cents
from delivery_impacts x
join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = x.tenant_id and e.id = x.element_id
join elements r on (r.confidential_root_id is null or conf_viewer_ok(r.confidential_root_id)) and r.tenant_id = x.tenant_id and r.id = x.request_id
join spaces rs on rs.tenant_id = r.tenant_id and rs.id = r.space_id
join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
left join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
where x.element_id = sqlc.arg(impact_id);

-- name: WorkPackageEpicSource :one
select e.title, p.ref::text as project_key, p.title as project_title, x.delivery_mode, ap.title as application, x.team_id, t.name as team, t.manager_id as lead,
       x.estimate_effort_days, x.impact_id
from ext_work_package x
join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = x.tenant_id and e.id = x.element_id
join elements p on (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) and p.tenant_id = x.tenant_id and p.id = x.project_id
join spaces ps on ps.tenant_id = p.tenant_id and ps.id = p.space_id
left join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
left join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
where x.element_id = sqlc.arg(work_package_id);

-- name: ExistingEpic :one
select case when true then coalesce(
		(select delivery_element_id from assignments where element_id = sqlc.arg(element_id) and team_id = sqlc.arg(team_id)
		   and status not in ('rejected', 'cancelled') and delivery_element_id is not null limit 1),
		(select ep.id from elements ep join element_types t on t.tenant_id = ep.tenant_id and t.id = ep.type_id and t.key = 'epic'
		   where ep.parent_id = sqlc.arg(element_id) and ep.deleted_at is null and (ep.confidential_root_id is null or conf_viewer_ok(ep.confidential_root_id)) limit 1)) end as epic_id;

-- name: SpaceKeyOf :one
select key from spaces where id = sqlc.arg(id);

-- name: AcceptImpactAssignment :exec
insert into assignments (tenant_id, element_id, team_id, status, scope_note, estimate_effort_days,
	estimate_cost_cents, delivery_element_id, responded_by, responded_at)
values (app_tenant(), sqlc.arg(element_id), sqlc.arg(team_id), 'accepted', sqlc.arg(scope_note)::text, sqlc.narg(effort_days), sqlc.narg(cost_cents),
	sqlc.arg(epic_id)::uuid, sqlc.narg(responded_by), now())
on conflict (tenant_id, element_id, team_id) where status not in ('rejected','cancelled')
do update set delivery_element_id = excluded.delivery_element_id, status = 'accepted';

-- name: AcceptWorkPackageAssignment :exec
insert into assignments (tenant_id, element_id, team_id, status, estimate_effort_days,
	delivery_element_id, responded_by, responded_at)
values (app_tenant(), sqlc.arg(element_id), sqlc.arg(team_id), 'accepted', sqlc.narg(effort_days), sqlc.arg(epic_id)::uuid, sqlc.narg(responded_by), now())
on conflict (tenant_id, element_id, team_id) where status not in ('rejected','cancelled')
do update set delivery_element_id = excluded.delivery_element_id, status = 'accepted';

-- name: SyncAssignmentStatus :exec
update assignments set status = sqlc.arg(status)::text where delivery_element_id = sqlc.arg(epic_id) and status <> sqlc.arg(status)::text;

-- name: IsAgileTeamWorkPackage :one
select coalesce((select delivery_mode = 'agile' and team_id is not null from ext_work_package where element_id = sqlc.arg(element_id)), false)::boolean;

-- name: ItemParentRef :one
select e.ref::text as ref, e.title, coalesce(o.name, '')::text as state from elements e
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.id = sqlc.arg(id) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: ItemSprintRef :one
select e.ref::text as ref, e.title, coalesce(o.name, '')::text as state from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'planned_in'
join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = r.tenant_id and e.id = r.target_id
join spaces ss on ss.tenant_id = e.tenant_id and ss.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where r.source_id = sqlc.arg(source_id) limit 1;

-- name: SpaceNameOf :one
select name from spaces where id = sqlc.arg(id);

-- name: EpicViews :many
select e.id, e.ref::text as ref, e.title, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category, s.key as space_key, t.name as team,
       p.ref as impact_key, ap.title as application, m.display_name as assignee
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join org_units t on t.tenant_id = s.tenant_id and t.space_id = s.id
left join elements p on (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) and p.tenant_id = e.tenant_id and p.id = e.parent_id
left join spaces ps on ps.tenant_id = p.tenant_id and ps.id = p.space_id
left join ext_impact x on x.tenant_id = e.tenant_id and x.element_id = e.parent_id
left join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
left join members m on m.tenant_id = e.tenant_id and m.id = e.assignee_id
where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = any(sqlc.arg(ids)::uuid[]) order by s.key, e.number;

-- name: PackagesOfEpic :many
select w.element_id::text from elements ep
join ext_work_package w on w.tenant_id = ep.tenant_id and (w.element_id = ep.parent_id or w.impact_id = ep.parent_id)
where ep.id = sqlc.arg(epic_id)::uuid and ep.parent_id is not null;
