-- name: CountLastingAdmins :one
select count(*) from members m
where m.status = 'active' and m.account_id is not null and m.access_until is null
  and exists (
	select 1 from role_assignments ra
	join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
	where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ra.expires_at is null
	  and r.permissions && array['*', 'tenant.admin']
	  and (ra.member_id = m.id
	       or ra.group_id in (select member_groups(m.id))
	          and not exists (select 1 from group_members x where x.member_id = m.id and x.expires_at is not null)));

-- name: MemberForExpiry :one
select status from members where id = sqlc.arg(id) and status <> 'anonymized' for update;

-- name: SetMemberAccessUntil :exec
update members set access_until = sqlc.narg(access_until),
	access_until_set_by = sqlc.narg(set_by)::uuid,
	access_until_reminded_at = null, updated_at = now() where id = sqlc.arg(id);

-- name: AssignmentForExpiry :one
select ra.role_id, ra.member_id, ra.group_id, r.permissions, r.expiry_max_days from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id where ra.id = sqlc.arg(id) and ra.space_id is null and ra.element_id is null and ra.discovery_id is null and ra.config_kind is null for update of ra;

-- name: SetAssignmentExpiresAt :exec
update role_assignments set expires_at = sqlc.narg(expires_at),
	expiry_set_by = sqlc.narg(set_by)::uuid,
	expiry_reminded_at = null where id = sqlc.arg(id);

-- name: SetGroupMemberExpiresAt :execrows
update group_members set expires_at = sqlc.narg(expires_at),
	expiry_set_by = sqlc.narg(set_by)::uuid,
	expiry_reminded_at = null where group_id = sqlc.arg(group_id) and member_id = sqlc.arg(member_id);

-- name: ListExpiring :many
select 'member'::text as kind, case when true then m.id end as member_id, m.display_name as member_name, null::uuid as group_id, ''::text as group_name, null::uuid as role_id, ''::text as role_name, m.access_until as expires_at, coalesce(sb.display_name, '')::text as set_by_name, null::uuid as assignment_id
from members m left join members sb on sb.tenant_id = m.tenant_id and sb.id = m.access_until_set_by
where m.access_until is not null and m.status in ('active', 'invited') and m.access_until < now() + make_interval(days => sqlc.arg(days)::int)
union all
select 'role', m.id, coalesce(m.display_name, ''), g.id, coalesce(g.name, ''), r.id, r.name, ra.expires_at, coalesce(sb.display_name, ''), ra.id
from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
left join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id
left join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
left join members sb on sb.tenant_id = ra.tenant_id and sb.id = ra.expiry_set_by
where ra.element_id is null and ra.discovery_id is null and ra.config_kind is null and ra.expires_at is not null and ra.expires_at < now() + make_interval(days => sqlc.arg(days)::int)
union all
select 'group', m.id, m.display_name, g.id, g.name, null::uuid, '', gm.expires_at, coalesce(sb.display_name, ''), null::uuid
from group_members gm join members m on m.tenant_id = gm.tenant_id and m.id = gm.member_id
join groups g on g.tenant_id = gm.tenant_id and g.id = gm.group_id
left join members sb on sb.tenant_id = gm.tenant_id and sb.id = gm.expiry_set_by
where gm.expires_at is not null and gm.expires_at < now() + make_interval(days => sqlc.arg(days)::int)
order by 8 limit 1000;
