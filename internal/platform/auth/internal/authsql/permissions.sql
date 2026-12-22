-- name: OrgPermissions :many
select distinct unnest(r.permissions)::text as permission
from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
  and assignment_active(ra.valid_from, ra.expires_at)
  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, sqlc.arg(member_id))
union
select distinct unnest(r.permissions)::text
from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
  and assignment_active(ra.valid_from, ra.expires_at)
  and ra.member_id in (select substituted_members(sqlc.arg(member_id)))
  and not r.permissions && array['*', 'tenant.admin', 'access.review', 'access.import'];

-- name: UnitPermissions :many
select p::text as permission, u::text[] as covered, unit_reach(u)::text[] as reached from (
  select p, perimeter_units(sqlc.arg(member_id), p) u from (select distinct unnest(g.permissions) as p from unit_grants(sqlc.arg(member_id)) g) x
  where unit_scoped_permission(p)
) y;

-- name: ExternalPermissions :many
select distinct unnest(r.permissions)::text as permission
from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
  and r.external_org and ra.member_id = sqlc.arg(member_id)::uuid
  and ra.expires_at is not null and assignment_active(ra.valid_from, ra.expires_at)
  and (r.expiry_max_days is null or ra.expires_at <= ra.valid_from + make_interval(days => r.expiry_max_days + 1));

-- name: MemberTypeOrSupplier :one
select coalesce((select member_type from members where id = sqlc.arg(member_id)::uuid), 'supplier')::text as member_type;

-- name: SupplierTokenVerified :one
select exists(select from api_tokens where id = sqlc.arg(token_id) and member_id = sqlc.arg(member_id) and mfa_verified);
