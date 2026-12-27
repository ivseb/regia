-- name: RoleAuthority :one
select r.delegable::boolean as delegable, (r.permissions && array['*', 'tenant.admin', 'access.review', 'access.import'])::boolean as admin_role,
	('unit' = any(r.scopes))::boolean as unit_scope,
	(sqlc.arg(unit_id)::uuid in (select managed_org_units(sqlc.narg(member_id)::uuid)))::boolean as managed
from roles r where r.id = sqlc.arg(role_id);

-- name: PermissionsHeldThrough :one
-- I permessi del ruolo che la persona riceverebbe attraverso il gruppo o l'unità titolare; vuoto se non ne fa parte.
select coalesce((select r.permissions from roles r where r.id = sqlc.arg(role_id)::uuid
	and (assignment_held(null, sqlc.narg(group_id)::uuid, sqlc.narg(holder_unit_id)::uuid, sqlc.arg(member_id)::uuid)
	  or sqlc.arg(holder_include_sub)::boolean and sqlc.narg(holder_unit_id)::uuid in (select member_unit_tree_ids(sqlc.arg(member_id)::uuid)))), '{}')::text[];

-- name: InsertAssignment :one
insert into role_assignments (tenant_id, role_id, unit_id, include_sub, member_id, group_id,
	holder_unit_id, holder_include_sub, valid_from, expires_at, origin, reason, granted_by)
	select app_tenant(), sqlc.arg(role_id)::uuid, u.id, not sqlc.arg(only_this_unit)::boolean, sqlc.narg(member_id)::uuid, sqlc.narg(group_id)::uuid,
	sqlc.narg(holder_unit_id)::uuid, sqlc.arg(holder_include_sub)::boolean, coalesce(sqlc.narg(valid_from)::text::date::timestamptz, now()),
	(sqlc.narg(until)::text::date + 1)::timestamptz, sqlc.arg(origin)::text, sqlc.arg(reason)::text, sqlc.narg(granted_by)::uuid
	from org_units u where u.id = sqlc.arg(unit_id)::uuid and not u.archived
	and (sqlc.narg(member_id)::uuid is null or exists (select from members m where m.id = sqlc.narg(member_id)::uuid and m.status = 'active' and m.member_type <> 'supplier'))
	returning id::text as id;

-- name: RevocableAssignment :one
select role_id::text as role_id, unit_id::text as unit_id, origin from role_assignments where id = sqlc.arg(id) and unit_id is not null
	and (expires_at is null or expires_at > now()) for update;

-- name: RevokeAssignment :exec
update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(),
	revoked_by = nullif(sqlc.arg(member_id)::text, '')::uuid, revoke_reason = nullif(sqlc.arg(reason)::text, '') where id = sqlc.arg(id);
