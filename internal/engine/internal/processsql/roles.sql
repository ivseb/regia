-- name: ElementRoleHolders :many
select r.key, coalesce(m.display_name, g.name, '')::text as holder
from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
where sh.element_id = @element_id::uuid and assignment_active(sh.valid_from, sh.expires_at);

-- name: ObjectRoleByKey :one
select id, name from roles where 'object' = any(scopes) and key = @key::text;

-- name: ObjectRoleIDByKey :one
select id from roles where 'object' = any(scopes) and key = @key::text;

-- name: HasRoleAssignment :one
select exists (select 1 from role_assignments where element_id = @element_id::uuid and role_id = @role_id::uuid
    and (member_id::text = @member_id::text or group_id::text = @group_id::text));

-- name: DeleteRoleAssignments :exec
delete from role_assignments where element_id = @element_id::uuid and role_id = @role_id::uuid;

-- name: ActiveMemberExists :one
select exists (select 1 from members where id::text = @member_id::text and status = 'active');

-- name: InsertManualRoleAssignment :exec
insert into role_assignments (tenant_id, element_id, role_id, member_id, group_id, granted_by, origin)
values (app_tenant(), @element_id::uuid, @role_id::uuid, sqlc.narg(member_id)::uuid, sqlc.narg(group_id)::uuid, sqlc.narg(granted_by)::uuid, 'manual') on conflict do nothing;

-- name: DeleteRoleHolder :execrows
delete from role_assignments where element_id = @element_id::uuid and role_id = @role_id::uuid
    and (member_id::text = @member_id::text or group_id::text = @group_id::text);

-- name: ListElementStakeholders :many
select r.key, r.name, sh.member_id, sh.group_id, coalesce(m.display_name, g.name, u.name, '')::text as holder
from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
left join org_units u on u.tenant_id = sh.tenant_id and u.id = sh.holder_unit_id
where sh.element_id = @element_id::uuid and assignment_active(sh.valid_from, sh.expires_at) order by r.key, 5;

-- name: ElementRolesHeldBy :many
-- I ruoli che una persona ha sull'elemento, dati a lei, a un suo gruppo o a una sua unità.
select distinct r.key::text as key from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
where sh.element_id = @element_id::uuid and r.key is not null and assignment_active(sh.valid_from, sh.expires_at)
  and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, @member_id::uuid)
order by 1;

-- name: GroupIDByName :one
select id from groups where lower(name) = lower(@name::text);
