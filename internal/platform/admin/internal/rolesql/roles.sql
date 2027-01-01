-- name: ListRoles :many
select r.id, r.key, r.name, r.description, r.permissions, r.created_at, r.emergency, r.external_org, r.expiry_max_days, r.scopes, r.menu_areas,
  coalesce((select jsonb_agg(jsonb_build_object('assignment_id', ra.id, 'id', m.id, 'name', m.display_name, 'status', m.status) order by lower(m.display_name))
            from role_assignments ra join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id
            where ra.role_id = r.id and ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and m.status <> 'anonymized'), '[]') as members,
  coalesce((select jsonb_agg(jsonb_build_object('assignment_id', ra.id, 'id', g.id, 'name', g.name) order by lower(g.name))
            from role_assignments ra join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
            where ra.role_id = r.id and ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null), '[]') as groups,
  coalesce((select array_agg(n.kind order by n.kind) from role_notices n
            where n.tenant_id = r.tenant_id and n.role_id = r.id and n.seen_at is null), '{}')::text[] as notices,
  (select count(*) from role_assignments ra where ra.role_id = r.id and (ra.unit_id is not null or ra.config_kind is not null)) as scoped_count
from roles r
where r.scopes && array['org', 'unit']
order by r.key is null, lower(r.name);

-- name: SeenRoleNotice :execrows
update role_notices set seen_at = now(), seen_by = sqlc.arg(seen_by)::uuid where role_id = sqlc.arg(role_id) and kind = sqlc.arg(kind) and seen_at is null;

-- name: InsertRole :exec
insert into roles (tenant_id, id, name, description, permissions) values (app_tenant(), sqlc.arg(id), sqlc.arg(name), sqlc.arg(description), sqlc.arg(permissions));

-- name: RoleForUpdate :one
select key, permissions from roles where id = sqlc.arg(id) for update;

-- name: UpdateRole :exec
update roles set name = sqlc.arg(name), description = sqlc.arg(description), permissions = sqlc.arg(permissions) where id = sqlc.arg(id);

-- name: SetRoleMenuAreas :execrows
update roles set menu_areas = sqlc.narg(areas)::text[] where id = sqlc.arg(id) and scopes && array['org', 'unit'];

-- name: RoleForDelete :one
select key, name, permissions from roles where id = sqlc.arg(id);

-- name: CountRoleAssignments :one
select count(*) from role_assignments where role_id = sqlc.arg(role_id);

-- name: DeleteRole :exec
delete from roles where id = sqlc.arg(id);

-- name: ListStakeholderRoles :many
select r.id, r.key::text as key, r.name, r.capabilities,
  (select count(distinct sh.element_id) from role_assignments sh where sh.role_id = r.id and sh.element_id is not null) as elements,
  coalesce((select jsonb_agg(distinct p.name) from process_definitions p
            join process_versions v on v.tenant_id = p.tenant_id and v.process_id = p.id and v.status in ('published', 'draft')
            where not p.archived and exists (select 1 from jsonb_path_query(v.definition, 'lax $.**') x
                                             where jsonb_typeof(x) = 'string' and x #>> '{}' = r.key)), '[]') as processes
from roles r where 'object' = any(r.scopes) and r.key is not null order by lower(r.name);

-- name: RoleKeyAndNameTaken :one
select exists (select 1 from roles where key = sqlc.arg(key)::text) as key_taken, exists (select 1 from roles where lower(name) = lower(sqlc.arg(name)::text)) as name_taken;

-- name: InsertStakeholderRole :exec
insert into roles (tenant_id, id, key, name, scopes) values (app_tenant(), sqlc.arg(id), sqlc.arg(key)::text, sqlc.arg(name), '{object}');

-- name: RenameStakeholderRole :execrows
update roles set name = sqlc.arg(name) where id = sqlc.arg(id) and 'object' = any(scopes);

-- name: StakeholderRoleBodyKinds :many
select distinct kind from governance_bodies where not archived order by 1;

-- name: StakeholderRoleKey :one
select key::text as key from roles where id = sqlc.arg(id) and 'object' = any(scopes) and key is not null;

-- name: SetStakeholderRoleCapabilities :exec
update roles set capabilities = sqlc.arg(capabilities)::jsonb where id = sqlc.arg(id);

-- Chi ha il ruolo oggi, per qualunque strada: un incarico suo, del suo gruppo o della sua unità, oppure il ruolo che
-- l'unità dà a chi ne fa parte.
-- name: RolePeople :one
select count(*) from members m where m.status <> 'anonymized' and (
  exists (select 1 from role_assignments ra where ra.role_id = sqlc.arg(role_id)::uuid and ra.revoked_at is null
    and assignment_active(ra.valid_from, ra.expires_at) and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id))
  or exists (select 1 from unit_members x join org_units u on u.tenant_id = x.tenant_id and u.id = x.unit_id
    where x.member_id = m.id and u.member_role_id = sqlc.arg(role_id)::uuid and unit_open(u.archived, u.expires_on)
      and (x.valid_to is null or x.valid_to >= current_date)));

-- name: RoleUnits :many
select name from org_units where member_role_id = sqlc.arg(role_id)::uuid and not archived order by lower(name);
