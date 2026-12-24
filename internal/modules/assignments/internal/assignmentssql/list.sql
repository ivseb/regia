-- name: ListForUnit :many
select ra.id::text as id, r.id::text as role_id, r.name as role_name,
	(case when ra.member_id is not null then 'member' when ra.group_id is not null then 'group' else 'unit' end)::text as holder_kind,
	coalesce(ra.member_id, ra.group_id, ra.holder_unit_id)::text as holder_id,
	coalesce(m.display_name, g.name, hu.name, '')::text as holder_name,
	case when true then ra.unit_id::text end as unit_id, coalesce(u.name, '')::text as unit_name, (not ra.include_sub)::boolean as only_this_unit, ra.valid_from, ra.expires_at,
	case when ra.expires_at is null then null else to_char(ra.expires_at - interval '1 second', 'YYYY-MM-DD') end as last_day, ra.origin, coalesce(ra.reason, '')::text as reason,
	assignment_active(ra.valid_from, ra.expires_at)::boolean as active,
	(ra.unit_id is not null and assignment_active(ra.valid_from, ra.expires_at) and ra.origin <> 'idp_rule'
	  and not r.permissions && array['*', 'tenant.admin', 'access.review', 'access.import'] and 'unit' = any(r.scopes)
	  and (sqlc.arg(acts_as_admin)::boolean or (r.delegable and ra.unit_id in (select managed_org_units(sqlc.narg(member_id)::uuid)))))::boolean as can_revoke,
	case when ra.confirm_by is null then null else to_char(ra.confirm_by, 'YYYY-MM-DD') end as confirm_by,
	(ra.confirm_by is not null and assignment_active(ra.valid_from, ra.expires_at)
	  and (sqlc.arg(acts_as_admin)::boolean or ra.unit_id in (select managed_org_units(sqlc.narg(member_id)::uuid))
	    or exists (select from unit_members um where um.member_id = ra.member_id and um.is_primary
	      and um.unit_id in (select managed_org_units(sqlc.narg(member_id)::uuid)))))::boolean as can_confirm
	from role_assignments ra
	join roles r on r.id = ra.role_id
	left join members m on m.id = ra.member_id
	left join groups g on g.id = ra.group_id
	left join org_units hu on hu.id = ra.holder_unit_id
	left join org_units u on u.id = ra.unit_id
	where ra.space_id is null and ra.element_id is null and ra.discovery_id is null and ra.config_kind is null and ra.unit_id = sqlc.arg(unit_id)::uuid
	order by assignment_active(ra.valid_from, ra.expires_at) desc, r.name, ra.valid_from desc;

-- name: ListForMember :many
select ra.id::text as id, r.id::text as role_id, r.name as role_name,
	(case when ra.member_id is not null then 'member' when ra.group_id is not null then 'group' else 'unit' end)::text as holder_kind,
	coalesce(ra.member_id, ra.group_id, ra.holder_unit_id)::text as holder_id,
	coalesce(m.display_name, g.name, hu.name, '')::text as holder_name,
	case when true then ra.unit_id::text end as unit_id, coalesce(u.name, '')::text as unit_name, (not ra.include_sub)::boolean as only_this_unit, ra.valid_from, ra.expires_at,
	case when ra.expires_at is null then null else to_char(ra.expires_at - interval '1 second', 'YYYY-MM-DD') end as last_day, ra.origin, coalesce(ra.reason, '')::text as reason,
	assignment_active(ra.valid_from, ra.expires_at)::boolean as active,
	(ra.unit_id is not null and assignment_active(ra.valid_from, ra.expires_at) and ra.origin <> 'idp_rule'
	  and not r.permissions && array['*', 'tenant.admin', 'access.review', 'access.import'] and 'unit' = any(r.scopes)
	  and (sqlc.arg(acts_as_admin)::boolean or (r.delegable and ra.unit_id in (select managed_org_units(sqlc.narg(member_id)::uuid)))))::boolean as can_revoke,
	case when ra.confirm_by is null then null else to_char(ra.confirm_by, 'YYYY-MM-DD') end as confirm_by,
	(ra.confirm_by is not null and assignment_active(ra.valid_from, ra.expires_at)
	  and (sqlc.arg(acts_as_admin)::boolean or ra.unit_id in (select managed_org_units(sqlc.narg(member_id)::uuid))
	    or exists (select from unit_members um where um.member_id = ra.member_id and um.is_primary
	      and um.unit_id in (select managed_org_units(sqlc.narg(member_id)::uuid)))))::boolean as can_confirm
	from role_assignments ra
	join roles r on r.id = ra.role_id
	left join members m on m.id = ra.member_id
	left join groups g on g.id = ra.group_id
	left join org_units hu on hu.id = ra.holder_unit_id
	left join org_units u on u.id = ra.unit_id
	where ra.space_id is null and ra.element_id is null and ra.discovery_id is null and ra.config_kind is null and (assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, sqlc.arg(subject_id)::uuid)
		or (ra.holder_include_sub and ra.holder_unit_id in (select member_unit_tree_ids(sqlc.arg(subject_id)::uuid))))
	order by assignment_active(ra.valid_from, ra.expires_at) desc, r.name, ra.valid_from desc;

-- name: UnitIsManaged :one
select (sqlc.arg(unit_id)::uuid in (select managed_org_units(sqlc.narg(member_id)::uuid)))::boolean as managed;

-- name: AssignableRoles :many
select r.id::text as id, r.name, coalesce(r.description, '')::text as description, r.delegable from roles r
where 'unit' = any(r.scopes) and not r.permissions && array['*', 'tenant.admin', 'access.review', 'access.import']
and (sqlc.arg(acts_as_admin)::boolean or (r.delegable and sqlc.arg(unit_id)::uuid in (select managed_org_units(sqlc.narg(member_id)::uuid))))
order by r.name;

-- name: ManagesUnits :one
select exists (select from org_units where manager_id = sqlc.arg(member_id)::uuid and not archived)::boolean as managed;
