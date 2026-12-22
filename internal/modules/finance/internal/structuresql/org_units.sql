-- name: OrgUnits :many
with recursive t(id, depth, sort, path) as (
	select u.id, 0, array[lower(u.name) || u.id::text], u.name::text from org_units u where u.parent_id is null
	union all
	select c.id, t.depth + 1, t.sort || (lower(c.name) || c.id::text), t.path || ' › ' || c.name
	from org_units c join t on c.parent_id = t.id
)
select u.id, u.name, u.parent_id, u.kind, u.code, u.manager_id,
       m.display_name as manager_name,
       u.archived, t.depth, t.path,
       (select count(*) from (select x.member_id from unit_members x where x.unit_id = u.id union select u.manager_id where u.manager_id is not null) p) as members,
       (select count(*) from org_units c where c.parent_id = u.id and (sqlc.arg(include_archived)::bool or not c.archived)) as children,
       u.expires_on, u.visibility, u.member_role_id, mr.name as member_role_name
from t join org_units u on u.id = t.id
left join members m on m.tenant_id = u.tenant_id and m.id = u.manager_id
left join roles mr on mr.tenant_id = u.tenant_id and mr.id = u.member_role_id
where (sqlc.arg(include_archived)::bool or not u.archived)
  and (sqlc.arg(q)::text = '' or lower(u.name) like '%' || sqlc.arg(q)::text || '%' or lower(coalesce(u.code, '')) like '%' || sqlc.arg(q)::text || '%')
order by t.sort limit sqlc.arg(max_rows)::int;

-- name: ActiveMemberExists :one
select exists (select 1 from members where id::text = $1 and status = 'active');

-- name: UnitKind :one
select kind from org_units where id::text = $1;

-- name: LockUnitKind :one
select kind from org_units where id::text = $1 for update;

-- name: InsertOrgUnit :exec
insert into org_units (tenant_id, id, name, parent_id, kind, code, manager_id, expires_on)
values (app_tenant(), sqlc.arg(id), sqlc.arg(name), sqlc.narg(parent_id), sqlc.arg(kind), sqlc.narg(code), sqlc.narg(manager_id), nullif(sqlc.arg(expires_on)::text, '')::date);

-- name: CountActiveChildren :one
select count(*) from org_units where parent_id::text = $1 and not archived;

-- name: PatchOrgUnit :exec
update org_units set
	name = case when sqlc.arg(set_name)::bool then sqlc.arg(new_name)::text else name end,
	kind = case when sqlc.arg(set_kind)::bool then sqlc.arg(new_kind)::text else kind end,
	code = case when sqlc.arg(set_code)::bool then sqlc.narg(new_code)::text else code end,
	manager_id = case when sqlc.arg(set_manager)::bool then sqlc.narg(new_manager_id)::uuid else manager_id end,
	archived = case when sqlc.arg(set_archived)::bool then sqlc.arg(new_archived)::bool else archived end,
	expires_on = case when sqlc.arg(set_expires)::bool then nullif(sqlc.arg(new_expires_on)::text, '')::date else expires_on end,
	visibility = case when sqlc.arg(set_visibility)::bool then sqlc.arg(new_visibility)::text else visibility end,
	member_role_id = case when sqlc.arg(set_member_role)::bool then sqlc.narg(new_member_role_id)::uuid else member_role_id end
where id::text = sqlc.arg(id)::text;

-- name: UnitRoleAllowed :one
select exists (select from roles where id::text = $1 and 'unit' = any(scopes)
	and not permissions && array['*', 'tenant.admin', 'access.review', 'access.import']);

-- name: UnitInSubtree :one
select sqlc.arg(candidate)::uuid in (select org_subtree(sqlc.arg(root)::uuid));

-- name: MoveOrgUnit :exec
update org_units set parent_id = sqlc.narg(parent_id) where id::text = sqlc.arg(id)::text;

-- name: OrgUnitMembers :many
with rel as (
	select x.member_id, x.finance_ref from unit_members x where x.unit_id::text = $1
	union all
	select u.manager_id, false from org_units u where u.id::text = $1 and u.manager_id is not null
), r as (
	select m.id, m.display_name, coalesce(m.email, '') as email,
	       case when m.id = (select manager_id from org_units where id::text = $1) then 'manager'
	            when bool_or(rel.finance_ref) then 'finance_ref' else 'member' end as role
	from rel join members m on m.id = rel.member_id
	where m.status <> 'anonymized'
	group by m.id, m.display_name, m.email
)
select id, display_name, email, role::text as role from r
order by case role when 'manager' then 0 when 'finance_ref' then 1 else 2 end, lower(display_name);

-- name: SetUnitManager :exec
update org_units set manager_id = $2 where id::text = $1;

-- name: ClearUnitManager :execrows
update org_units set manager_id = null where id::text = $1 and manager_id::text = $2;

-- name: SetFinanceRef :exec
insert into unit_members (tenant_id, unit_id, member_id, finance_ref) values (app_tenant(), $1, $2, $3)
on conflict (tenant_id, unit_id, member_id) do update set finance_ref = excluded.finance_ref;

-- name: RemoveUnitMember :execrows
delete from unit_members where unit_id::text = $1 and member_id::text = $2;

-- name: People :many
with recursive t(id, path) as (
	select u.id, u.name::text from org_units u where u.parent_id is null
	union all
	select c.id, t.path || ' › ' || c.name from org_units c join t on c.parent_id = t.id
), rel(member_id, unit_id, role) as (
	select x.member_id, x.unit_id, case when x.finance_ref then 'finance_ref' else 'member' end from unit_members x
	union
	select u.manager_id, u.id, 'manager' from org_units u where u.manager_id is not null
)
select m.id as member_id, m.display_name, coalesce(m.email, '')::text as email, u.id as unit_id, u.name as unit_name, t.path,
       (case when bool_or(r.role = 'manager') then 'manager' when bool_or(r.role = 'finance_ref') then 'finance_ref' else 'member' end)::text as role
from members m
join rel r on r.member_id = m.id
join org_units u on u.id = r.unit_id and not u.archived
join t on t.id = u.id
where m.status = 'active' and (sqlc.arg(q)::text = '' or lower(m.display_name) like '%' || sqlc.arg(q)::text || '%' or lower(coalesce(m.email, '')) like '%' || sqlc.arg(q)::text || '%')
group by m.id, m.display_name, m.email, u.id, u.name, t.path
order by lower(m.display_name), t.path;

-- name: ActiveUnitsForImport :many
select id, name, kind, code, parent_id, manager_id from org_units where not archived;

-- name: ActiveMemberByEmail :one
select id from members where lower(email) = $1 and status = 'active';

-- name: ImportCreateUnit :exec
insert into org_units (tenant_id, id, name, kind, code, manager_id) values (app_tenant(), $1, $2, $3, sqlc.narg(code), sqlc.narg(manager_id));

-- name: ImportUpdateUnit :exec
update org_units set name = sqlc.arg(name), kind = case when sqlc.arg(set_kind)::bool and kind <> 'team' then sqlc.arg(new_kind)::text else kind end,
	code = case when sqlc.arg(new_code)::text <> '' then sqlc.arg(new_code)::text else code end,
	manager_id = case when sqlc.arg(new_manager)::text <> '' then sqlc.arg(new_manager)::text::uuid else manager_id end
where id = sqlc.arg(id);

-- name: ImportSetParent :exec
update org_units set parent_id = sqlc.narg(parent_id) where id = sqlc.arg(id);

-- name: ImportMarkFinanceRef :exec
insert into unit_members (tenant_id, unit_id, member_id, finance_ref) values (app_tenant(), $1, $2, true)
on conflict (tenant_id, unit_id, member_id) do update set finance_ref = true;
