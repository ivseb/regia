-- name: MemberForSync :one
select status, member_type, btrim(coalesce(idp_department, ''))::text as department from members
where id = sqlc.arg(id) and status <> 'anonymized';

-- name: PrimaryUnit :one
select case when true then (select unit_id::text from unit_members where member_id = sqlc.arg(member_id) and is_primary
	and (valid_to is null or valid_to >= current_date)) end as unit_id;

-- name: PlacementOf :one
select case when true then idp_match_unit(sqlc.arg(department)::text)::text end as target,
	case when true then (select unit_id::text from unit_members where member_id = sqlc.arg(member_id)::uuid and is_primary) end as current;

-- name: DemotePrimary :exec
update unit_members set is_primary = false,
	valid_to = case when origin = 'idp' then current_date - 1 else valid_to end
where member_id = sqlc.arg(member_id) and is_primary;

-- name: PlaceIdpPrimary :exec
insert into unit_members (tenant_id, unit_id, member_id, is_primary, origin)
values (app_tenant(), sqlc.arg(unit_id)::uuid, sqlc.arg(member_id)::uuid, true, 'idp')
on conflict (tenant_id, unit_id, member_id) do update set is_primary = true, valid_to = null;

-- name: CloseIdpPrimary :execrows
update unit_members set is_primary = false, valid_to = current_date - 1
where member_id = sqlc.arg(member_id) and is_primary and origin = 'idp';

-- name: DesiredGrants :many
select distinct mp.role_id::text as role_id, mp.scope, coalesce(nullif(g.display_name, ''), g.external_id)::text as rule_name
from idp_group_members igm
join idp_group_mappings mp on mp.tenant_id = igm.tenant_id and mp.idp_group_id = igm.idp_group_id and mp.role_id is not null
join idp_groups g on g.tenant_id = mp.tenant_id and g.id = mp.idp_group_id
where igm.member_id = sqlc.arg(member_id) order by 3;

-- name: HeldRuleGrants :many
select id::text as id, role_id::text as role_id, coalesce(unit_id::text, '')::text as unit_id from role_assignments
where member_id = sqlc.arg(member_id)::uuid and origin = 'idp_rule' and revoked_at is null and element_id is null and space_id is null
and (expires_at is null or expires_at > now()) for update;

-- name: InsertRuleGrant :one
insert into role_assignments (tenant_id, role_id, member_id, unit_id, include_sub, origin, reason)
values (app_tenant(), sqlc.arg(role_id)::uuid, sqlc.arg(member_id)::uuid, nullif(sqlc.arg(unit_id)::text, '')::uuid, true, 'idp_rule', left(sqlc.arg(reason)::text, 500)) returning id::text as id;

-- name: RevokeRuleGrant :exec
update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(),
	revoke_reason = sqlc.arg(reason)::text where id = sqlc.arg(id);
