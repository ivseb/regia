-- name: SnapshotRoleAssignments :many
-- Ruoli dati direttamente alle persone (solo ruoli senza ambito), filtrati per ruolo se roles non è vuoto.
select ra.id as assignment_id, r.id as role_id, r.name as role_name, r.permissions, m.id as member_id, m.display_name,
       coalesce(nullif(m.email, ''), a.email, '')::text as email, m.member_type, m.origin, m.status, a.last_login_at, ra.expires_at
from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id
left join accounts a on a.id = m.account_id
where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and m.status in ('active', 'invited')
  and (cardinality(sqlc.arg(roles)::uuid[]) = 0 or r.id = any(sqlc.arg(roles)::uuid[]))
order by lower(m.display_name), lower(r.name);

-- name: SnapshotGroupMembers :many
-- Appartenenze ai gruppi (esclusi i gruppi di sistema), con i ruoli del gruppo e se lo governa l'IdP.
select g.id as group_id, g.name as group_name, m.id as member_id, m.display_name, coalesce(nullif(m.email, ''), a.email, '')::text as email,
       m.member_type, m.origin, m.status, a.last_login_at, gm.expires_at,
       exists (select 1 from idp_group_mappings x where x.group_id = g.id) as idp_managed,
       coalesce((select array_agg(r.name order by r.name) from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
                 where ra.group_id = g.id and ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null), '{}')::text[] as roles
from group_members gm
join groups g on g.tenant_id = gm.tenant_id and g.id = gm.group_id
join members m on m.tenant_id = gm.tenant_id and m.id = gm.member_id
left join accounts a on a.id = m.account_id
where g.system_kind is null and m.status in ('active', 'invited')
  and (cardinality(sqlc.arg(groups)::uuid[]) = 0 or g.id = any(sqlc.arg(groups)::uuid[]))
order by lower(m.display_name), lower(g.name);

-- name: SnapshotGroupRoles :many
-- Ruoli dati ai gruppi.
select ra.id as assignment_id, r.id as role_id, r.name as role_name, r.permissions, g.id as group_id, g.name as group_name, g.system_kind is not null as system_group,
       (select count(*) from group_members x where x.group_id = g.id) as members, exists (select 1 from idp_group_mappings x where x.group_id = g.id) as idp_managed,
       ra.expires_at
from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
  and (cardinality(sqlc.arg(groups)::uuid[]) = 0 or g.id = any(sqlc.arg(groups)::uuid[]))
  and (cardinality(sqlc.arg(roles)::uuid[]) = 0 or r.id = any(sqlc.arg(roles)::uuid[]))
order by lower(g.name), lower(r.name);

-- name: SnapshotExternals :many
-- Persone senza ruoli propri né di gruppo (gli esterni), con quanti oggetti condivisi hanno.
select m.id as member_id, m.display_name, coalesce(nullif(m.email, ''), a.email, '')::text as email, m.member_type, m.origin, m.status, a.last_login_at,
       m.access_until, (select count(*) from role_assignments sh where sh.member_id = m.id and sh.element_id is not null) as stakes
from members m left join accounts a on a.id = m.account_id
where m.status in ('active', 'invited')
  and not exists (select 1 from role_assignments ra where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and assignment_held(ra.member_id, null::uuid, ra.holder_unit_id, m.id))
  and not exists (select 1 from role_assignments ra join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
                  where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and g.system_kind is null and ra.group_id in (select member_groups(m.id)))
order by lower(m.display_name);
