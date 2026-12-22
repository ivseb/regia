-- name: ListRules :many
select mp.id::text as id, g.id::text as idp_group_id, coalesce(nullif(g.display_name, ''), g.external_id)::text as idp_group_name,
	r.id::text as role_id, r.name as role_name, mp.scope
from idp_group_mappings mp join idp_groups g on g.tenant_id = mp.tenant_id and g.id = mp.idp_group_id
join roles r on r.tenant_id = mp.tenant_id and r.id = mp.role_id
where mp.role_id is not null order by lower(coalesce(nullif(g.display_name, ''), g.external_id)), r.name;

-- name: RoleOptions :many
select id::text as id, name, scopes from roles
where not permissions && array['*', 'tenant.admin', 'access.review', 'access.import'] and (scopes && array['org', 'unit']) order by name;

-- name: CheckRule :one
select exists (select from idp_groups where id = sqlc.arg(idp_group_id)::uuid)::boolean as group_ok,
	exists (select from roles r where r.id = sqlc.arg(role_id)::uuid and not r.permissions && array['*', 'tenant.admin', 'access.review', 'access.import']
	  and (case when sqlc.arg(scope)::text = 'org' then 'org' else 'unit' end) = any(r.scopes))::boolean as role_ok;

-- name: InsertRule :one
insert into idp_group_mappings (tenant_id, idp_group_id, role_id, scope, created_by)
values (app_tenant(), sqlc.arg(idp_group_id)::uuid, sqlc.arg(role_id)::uuid, sqlc.arg(scope)::text, nullif(sqlc.arg(member_id)::text, '')::uuid)
on conflict (tenant_id, idp_group_id, role_id, scope) where role_id is not null do nothing returning id::text as id;

-- name: DeleteRule :one
delete from idp_group_mappings where id = sqlc.arg(id) and role_id is not null
returning idp_group_id::text as idp_group_id, role_id::text as role_id, scope;

-- name: IdpGroupMembers :many
select member_id::text from idp_group_members where idp_group_id = sqlc.arg(idp_group_id)::uuid;

-- name: PreviewRule :one
with people as (
	select m.display_name, (select um.unit_id from unit_members um where um.member_id = m.id and um.is_primary
	  and (um.valid_to is null or um.valid_to >= current_date) limit 1) as unit_id
	from idp_group_members igm join members m on m.id = igm.member_id and m.status = 'active' and m.member_type = 'standard'
	where igm.idp_group_id = sqlc.arg(idp_group_id)::uuid
) select count(*) filter (where (unit_id is not null or sqlc.arg(scope)::text = 'org'))::int as people,
	count(distinct unit_id) filter (where sqlc.arg(scope)::text = 'primary_unit')::int as units,
	count(*) filter (where not (unit_id is not null or sqlc.arg(scope)::text = 'org'))::int as without_unit,
	coalesce((array_agg(display_name order by display_name) filter (where (unit_id is not null or sqlc.arg(scope)::text = 'org')))[1:5], '{}')::text[] as names,
	coalesce((array_agg(display_name order by display_name) filter (where not (unit_id is not null or sqlc.arg(scope)::text = 'org')))[1:5], '{}')::text[] as without_names
	from people;

-- name: PreviewExternals :one
select count(*)::int from idp_group_members igm join members m on m.id = igm.member_id
where igm.idp_group_id = sqlc.arg(idp_group_id)::uuid and m.status = 'active' and m.member_type <> 'standard' and m.member_type <> 'service';
