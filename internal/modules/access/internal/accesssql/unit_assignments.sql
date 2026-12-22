-- name: OrgUnitChain :many
-- Padre e responsabile di ogni unità non archiviata, per risalire la catena dei responsabili.
select id, parent_id, manager_id from org_units where not archived;

-- name: SnapshotUnitAssignments :many
-- Incarichi attivi su unità e oggetti, esclusi quelli che nascono dall'IdP, d'emergenza o di sistema.
select ra.id as assignment_id, r.id as role_id, r.name as role_name, r.permissions, ra.member_id, ra.group_id, ra.holder_unit_id,
       coalesce(m.display_name, g.name, hu.name, '')::text as holder, ra.unit_id, u.name as unit_name, ra.element_id, e.ref as element_ref, e.title as element_title,
       e.unit_id as element_unit_id, ra.origin, ra.expires_at, coalesce(ra.reason, '')::text as reason
from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
left join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id
left join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
left join org_units hu on hu.tenant_id = ra.tenant_id and hu.id = ra.holder_unit_id
left join org_units u on u.tenant_id = ra.tenant_id and u.id = ra.unit_id
left join elements e on e.tenant_id = ra.tenant_id and e.id = ra.element_id and e.deleted_at is null
where (ra.unit_id is not null or e.id is not null) and ra.revoked_at is null and assignment_active(ra.valid_from, ra.expires_at)
  and ra.origin not in ('idp', 'idp_rule', 'emergency', 'system') and (m.id is null or m.status in ('active', 'invited'))
  and (cardinality(sqlc.arg(roles)::uuid[]) = 0 or r.id = any(sqlc.arg(roles)::uuid[]))
order by lower(coalesce(m.display_name, g.name, hu.name, '')), lower(r.name);

-- name: RevokeUnitAssignment :one
-- Toglie l'incarico per decisione del revisore: resta nella storia con chi l'ha tolto e il motivo. Nessuna riga: era già tolto.
update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(),
    revoked_by = sqlc.narg(revoked_by)::uuid, revoke_reason = nullif(sqlc.arg(reason)::text, '')
where id = sqlc.arg(id) and (unit_id is not null or element_id is not null) and revoked_at is null
  and (expires_at is null or expires_at > now())
returning unit_id, element_id;
