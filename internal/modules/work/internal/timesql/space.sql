-- name: TeamSpaces :many
select s.id as space_id, s.key, s.name, t.id as team_id, t.name as team, t.manager_id as lead_id, m.display_name as lead,
       (select count(*) from elements e join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id
         where e.space_id = s.id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.resolved_at is null and et.module = 'work' and et.key not in ('sprint', 'epic'))::int as open,
       case when true then sp.key end as active_sprint, case when true then sp.title end as active_sprint_title,
       exists (select 1 from unit_members tm where tm.unit_id = t.id and tm.member_id::text = sqlc.arg(member_id)::text) as mine
from org_units t
join spaces s on s.tenant_id = t.tenant_id and s.id = t.space_id
left join members m on m.tenant_id = t.tenant_id and m.id = t.manager_id
left join lateral (
	select e.ref as key, e.title from elements e
	join spaces ss on ss.tenant_id = e.tenant_id and ss.id = e.space_id
	join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id and et.key = 'sprint'
	join options o on o.tenant_id = e.tenant_id and o.id = e.state_id and o.category = 'in_progress'
	where e.space_id = s.id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) order by e.start_at nulls last limit 1) sp on true
where t.kind = 'team' and not t.archived and not s.archived and ((select scope_focus()) is null or (select scope_focus()->'ids') ? s.id::text) and program_space_access(s.id,conf_viewer())
order by t.name;

-- name: TeamsWithoutSpace :many
select id, name from org_units where kind = 'team' and space_id is null and not archived and ((select scope_focus()) is null or (select scope_focus()->'ids') ? id::text) order by name;

-- name: SpaceKeyUsed :one
select exists (select 1 from spaces where key = $1);

-- name: LockTeam :one
select name, manager_id, space_id from org_units where kind = 'team' and id::text = $1 for update;

-- name: InsertTeamSpace :exec
insert into spaces (tenant_id, id, key, name, kind, lead_id, settings)
values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(name), 'project', sqlc.narg(lead_id), jsonb_build_object('team_id', sqlc.arg(team_id)::text));

-- name: AddSpaceTypes :exec
insert into space_types (tenant_id, space_id, type_id)
select app_tenant(), sqlc.arg(space_id)::uuid, id from element_types where key = any(sqlc.arg(keys)::text[]) on conflict do nothing;

-- name: SetTeamSpace :exec
update org_units set space_id = $2 where kind = 'team' and id::text = $1;
