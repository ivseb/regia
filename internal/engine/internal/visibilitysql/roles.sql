-- name: RoleCapabilities :many
select key, capabilities
from roles
where 'object' = any(scopes) and key is not null;

-- name: HasRoleAmong :many
-- Gli elementi dell'elenco su cui la persona ha, da sé o con un gruppo o un'unità, uno dei ruoli indicati.
select distinct sh.element_id::text as id from role_assignments sh
    join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
    where sh.element_id = any(@ids::uuid[]) and r.key = any(@roles::text[])
      and assignment_active(sh.valid_from, sh.expires_at)
      and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, @member_id::uuid);
