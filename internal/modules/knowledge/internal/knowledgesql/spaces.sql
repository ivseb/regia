-- name: ListSpaces :many
select s.id::text as id, s.key, s.name, coalesce(s.description, '') as description, coalesce(s.settings->>'access', 'open')::text as access, s.lead_id as lead_id,
	coalesce(m.display_name, '') as lead,
	(select count(*) from elements e where e.tenant_id = s.tenant_id and e.space_id = s.id and e.type_id = t.id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))::int as pages,
	case when true then (select max(e.updated_at) from elements e where e.tenant_id = s.tenant_id and e.space_id = s.id and e.type_id = t.id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))) end as updated_at,
	space_access(s.id, sqlc.narg(member_id)::uuid) as permissions, s.archived
from spaces s
	join element_types t on t.tenant_id = s.tenant_id and t.key = 'page'
	left join members m on m.tenant_id = s.tenant_id and m.id = s.lead_id
where s.kind = 'knowledge' and not s.archived and ((select scope_focus()) is null or (select scope_focus()->'ids') ? s.id::text) order by lower(s.name);

-- name: ArchivedSpaces :many
select s.id::text as id, s.key, s.name, coalesce(s.description, '') as description, coalesce(s.settings->>'access', 'open')::text as access, s.lead_id as lead_id,
	coalesce(m.display_name, '') as lead,
	(select count(*) from elements e where e.tenant_id = s.tenant_id and e.space_id = s.id and e.type_id = t.id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))::int as pages,
	case when true then (select max(e.updated_at) from elements e where e.tenant_id = s.tenant_id and e.space_id = s.id and e.type_id = t.id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))) end as updated_at,
	space_access(s.id, sqlc.narg(member_id)::uuid) as permissions, s.archived
from spaces s
	join element_types t on t.tenant_id = s.tenant_id and t.key = 'page'
	left join members m on m.tenant_id = s.tenant_id and m.id = s.lead_id
where s.kind = 'knowledge' and s.archived order by lower(s.name);

-- name: SpaceByKey :one
select s.id::text as id, s.key, s.name, coalesce(s.description, '') as description, coalesce(s.settings->>'access', 'open')::text as access, s.lead_id as lead_id,
	coalesce(m.display_name, '') as lead,
	(select count(*) from elements e where e.tenant_id = s.tenant_id and e.space_id = s.id and e.type_id = t.id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))::int as pages,
	case when true then (select max(e.updated_at) from elements e where e.tenant_id = s.tenant_id and e.space_id = s.id and e.type_id = t.id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))) end as updated_at,
	space_access(s.id, sqlc.narg(member_id)::uuid) as permissions, s.archived
from spaces s
	join element_types t on t.tenant_id = s.tenant_id and t.key = 'page'
	left join members m on m.tenant_id = s.tenant_id and m.id = s.lead_id
where s.kind = 'knowledge' and s.key = sqlc.arg(key)::text;

-- name: InsertSpace :exec
insert into spaces (tenant_id, id, key, name, kind, description, lead_id, settings)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(key)::text, sqlc.arg(name)::text, 'knowledge', sqlc.arg(description)::text, sqlc.narg(lead_id)::uuid,
  jsonb_build_object('access', sqlc.arg(access)::text));

-- name: AttachPageType :exec
insert into space_types (tenant_id, space_id, type_id)
select app_tenant(), sqlc.arg(space_id)::uuid, id from element_types where key = sqlc.arg(type_key);

-- name: AssignEditor :exec
insert into role_assignments (tenant_id, id, role_id, member_id, space_id)
select app_tenant(), sqlc.arg(id)::uuid, r.id, sqlc.arg(member_id)::uuid, sqlc.arg(space_id)::uuid from roles r where r.key = 'editor';

-- name: UpdateSpace :exec
update spaces set name = coalesce(sqlc.narg(name)::text, name), description = coalesce(sqlc.narg(description)::text, description),
	settings = case when sqlc.narg(access)::text is null then settings else jsonb_set(settings, '{access}', to_jsonb(sqlc.narg(access)::text)) end,
	lead_id = case when sqlc.arg(set_lead)::boolean then nullif(sqlc.arg(lead_id)::text, '')::uuid else lead_id end,
	archived = coalesce(sqlc.narg(archived)::boolean, archived)
where id = sqlc.arg(id)::uuid;

-- name: SpaceAccess :many
select ra.id::text as id, coalesce(r.key, '')::text as role_key, r.name as role_name,
       case when r.permissions && array['*', 'element.write'] then 'write'
            when r.permissions && array['element.read'] then 'read' else 'none' end::text as level,
       ra.member_id, ra.group_id, coalesce(m.display_name, g.name, '')::text as name
from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
left join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id
left join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
where ra.space_id = sqlc.arg(space_id)::uuid order by 4, 7;

-- name: RoleByRef :one
select id::text as id, permissions from roles where key = sqlc.arg(ref)::text or id::text = sqlc.arg(ref)::text limit 1;

-- name: GroupExists :one
select exists (select 1 from groups where id::text = sqlc.arg(group_id)::text)::bool as present;

-- name: SpaceGrantExists :one
select exists (select 1 from role_assignments where space_id = sqlc.arg(space_id)::uuid and role_id = sqlc.arg(role_id)::uuid
	and (member_id::text = sqlc.arg(member_id)::text or group_id::text = sqlc.arg(group_id)::text))::bool as present;

-- name: InsertSpaceGrant :exec
insert into role_assignments (tenant_id, id, role_id, member_id, group_id, space_id)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(role_id)::uuid, sqlc.narg(member_id)::uuid, sqlc.narg(group_id)::uuid, sqlc.arg(space_id)::uuid);

-- name: RevokeSpaceGrant :execrows
delete from role_assignments where id::text = sqlc.arg(id)::text and space_id = sqlc.arg(space_id)::uuid;
