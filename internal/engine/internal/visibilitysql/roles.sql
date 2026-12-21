-- name: RoleCapabilities :many
select key, capabilities
from roles
where 'object' = any(scopes) and key is not null;

-- name: HasRole :one
select exists (
    select 1 from role_assignments sh
    join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
    where sh.element_id = @element_id::uuid and r.key = any(@roles::text[])
      and assignment_active(sh.valid_from, sh.expires_at)
      and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, @member_id::uuid)
);
