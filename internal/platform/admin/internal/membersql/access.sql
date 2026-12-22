-- name: MemberIDExists :one
select exists (select 1 from members where id = sqlc.arg(id));

-- name: MemberGroups :many
select g.id, g.name from groups g
where g.id in (select group_id from group_members where member_id = sqlc.arg(member_id)) order by g.name;

-- name: AccessGrants :many
select r.id, r.name, r.permissions, ra.group_id, (ra.member_id is not null)::bool as is_member, sp.name as space
from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
left join spaces sp on sp.tenant_id = ra.tenant_id and sp.id = ra.space_id
where ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and (ra.member_id = sqlc.arg(member_id)::uuid or ra.group_id is not null)
order by r.name;

-- name: RolePermissions :one
select coalesce(array_agg(distinct p), '{}')::text[] from (
	select unnest(permissions) p from roles where id = any(sqlc.arg(role_ids)::uuid[])) x;

-- name: GroupPermissions :one
select coalesce(array_agg(distinct p), '{}')::text[] from (
		select unnest(r.permissions) p from role_assignments ra
		join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ra.group_id = any(sqlc.arg(group_ids)::uuid[])) x;

-- name: AssignmentToRevoke :one
select ra.role_id, ra.member_id, ra.group_id, r.permissions from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id where ra.id = sqlc.arg(id) and ra.element_id is null and ra.discovery_id is null and ra.config_kind is null for update of ra;

-- name: DeleteRoleAssignment :exec
delete from role_assignments where id = sqlc.arg(id);

-- name: GroupIsSystem :one
select (system_kind is not null)::bool as system from groups where id = sqlc.arg(id);

-- name: DeleteGroupMember :execrows
delete from group_members where group_id = sqlc.arg(group_id) and member_id = sqlc.arg(member_id);

-- name: GroupIdPManaged :one
select exists (select 1 from idp_group_mappings where group_id = sqlc.arg(group_id)::uuid);

-- name: AnyGroupIdPManaged :one
select exists (select 1 from idp_group_mappings where group_id = any(sqlc.arg(group_ids)::uuid[]));

-- name: RoleAssignmentExists :one
select exists (select 1 from role_assignments where role_id = sqlc.arg(role_id) and space_id is null and element_id is null and unit_id is null and discovery_id is null and config_kind is null
	and member_id is not distinct from sqlc.narg(member_id)::uuid and group_id is not distinct from sqlc.narg(group_id)::uuid);

-- name: InsertRoleAssignment :exec
insert into role_assignments (tenant_id, id, role_id, member_id, group_id, expires_at)
values (app_tenant(), sqlc.arg(id), sqlc.arg(role_id), sqlc.narg(member_id), sqlc.narg(group_id), sqlc.narg(expires_at));

-- name: RoleForAssignment :one
select permissions, external_org, expiry_max_days from roles where id = sqlc.arg(id);

-- name: MemberKind :one
select status, member_type from members where id = sqlc.arg(id);
