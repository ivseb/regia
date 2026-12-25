-- name: MarkMovedAssignments :many
with recursive old_t(id) as (
	select sqlc.arg(from_unit)::uuid union select o.id from org_units o join old_t on o.parent_id = old_t.id
), new_t(id) as (
	select sqlc.arg(to_unit)::uuid union select o.id from org_units o join new_t on o.parent_id = new_t.id
) update role_assignments ra set confirm_by = current_date + sqlc.arg(confirm_days)::int
	where ra.member_id = sqlc.arg(member_id)::uuid and ra.origin in ('manual', 'manager') and ra.confirm_by is null and ra.revoked_at is null and (ra.expires_at is null or ra.expires_at > now())
	and ra.element_id is null and ra.space_id is null and ra.discovery_id is null and ra.config_kind is null
	and ra.unit_id in (select id from old_t) and ra.unit_id not in (select id from new_t)
	returning ra.id::text as id;

-- name: MovedNotice :one
select m.display_name, f.name as from_name, t.name as to_name, to_char(current_date + sqlc.arg(confirm_days)::int, 'YYYY-MM-DD') as at,
	array(select x from unnest(array[f.manager_id, t.manager_id]) x where x is not null and x <> sqlc.arg(member_id)::uuid)::text[] as managers
from members m, org_units f, org_units t where m.id = sqlc.arg(member_id)::uuid and f.id = sqlc.arg(from_unit)::uuid and t.id = sqlc.arg(to_unit)::uuid;

-- name: PendingConfirmation :one
select ra.unit_id::text as unit_id, ra.member_id::text as member_id,
	(sqlc.arg(acts_as_admin)::boolean or ra.unit_id in (select managed_org_units(nullif(sqlc.arg(actor_member_id)::text, '')::uuid))
	or exists (select from unit_members um where um.member_id = ra.member_id and um.is_primary
	  and um.unit_id in (select managed_org_units(nullif(sqlc.arg(actor_member_id)::text, '')::uuid))))::boolean as allowed
from role_assignments ra where ra.id = sqlc.arg(id) and ra.confirm_by is not null and ra.revoked_at is null and (ra.expires_at is null or ra.expires_at > now())
	and ra.element_id is null and ra.space_id is null and ra.discovery_id is null and ra.config_kind is null for update;

-- name: ClearConfirmation :exec
update role_assignments set confirm_by = null where id = sqlc.arg(id);

-- name: LapsedConfirmations :many
select ra.id::text as id, ra.member_id::text as member_id, ra.unit_id::text as unit_id, m.display_name as member_name, u.name as unit_name, r.name as role_name,
	array(select x from unnest(array[u.manager_id, ra.member_id]) x where x is not null)::text[] as notify
from role_assignments ra join members m on m.id = ra.member_id join org_units u on u.id = ra.unit_id
join roles r on r.id = ra.role_id
where ra.confirm_by < current_date and ra.revoked_at is null and (ra.expires_at is null or ra.expires_at > now())
	and ra.element_id is null and ra.space_id is null and ra.discovery_id is null and ra.config_kind is null for update of ra skip locked;

-- name: RevokeNotConfirmed :exec
update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(),
	revoke_reason = 'not_confirmed', confirm_by = null where id = sqlc.arg(id);

-- name: AdminMembers :many
select m.id from members m where m.status = 'active' and org_holds(m.id, 'tenant.admin');
