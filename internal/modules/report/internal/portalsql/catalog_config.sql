-- name: CatalogTypes :many
select t.key, t.name from element_types t
where t.module in ('strategy', 'core', 'grc') and t.archived_at is null and exists (select 1 from space_types st where st.type_id = t.id)
order by t.name;

-- name: CatalogRoles :many
select key::text as key, name from roles where 'object' = any(scopes) and key is not null order by name;

-- name: CatalogTeams :many
select id::text as key, name from org_units where kind = 'team' and not archived order by lower(name);

-- name: CatalogGroups :many
select id::text as key, name from groups where system_kind is null order by lower(name);

-- name: ActiveStandardMember :one
select exists (select 1 from members where id = $1 and status = 'active' and member_type = 'standard');

-- name: ObjectRoleExists :one
select exists (select 1 from roles where key = sqlc.arg(key)::text and 'object' = any(scopes));

-- name: RequesterRoleExists :one
select exists (select 1 from roles where key = 'requester' and 'object' = any(scopes));

-- name: TeamExists :one
select exists (select 1 from org_units where kind = 'team' and id = $1);

-- name: TeamLead :one
select manager_id from org_units where id = $1 and not archived;

-- name: InsertTag :exec
insert into tags (tenant_id, name) values (app_tenant(), $1) on conflict do nothing;

-- name: TagElement :exec
insert into element_tags (tenant_id, element_id, tag_id)
select app_tenant(), sqlc.arg(element_id), id from tags where owner_id is null and lower(name) = lower(sqlc.arg(name)) on conflict do nothing;

-- name: AddComment :exec
insert into comments (tenant_id, id, element_id, author_id, body, body_text) values (app_tenant(), $1, $2, $3, $4, $5);

-- name: SponsorPresent :one
select exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
where sh.element_id = sqlc.arg(element_id)::uuid and r.key = 'sponsor');

-- name: RequestingUnit :one
select coalesce(requesting_unit_id::text, '') from ext_demand where element_id = $1;

-- Il responsabile dell'unità o, se è la persona da saltare (chi ha aperto la richiesta), il primo diverso sopra di lei.
-- name: UnitManager :one
with recursive up(id, parent_id, manager_id, depth) as (
	select u.id, u.parent_id, u.manager_id, 0 from org_units u where u.id = sqlc.arg(unit_id)::uuid
	union all
	select p.id, p.parent_id, p.manager_id, up.depth + 1 from up join org_units p on p.id = up.parent_id
	where up.manager_id = sqlc.narg(skip)::uuid and up.depth < 50
)
select up.manager_id from up join members m on m.id = up.manager_id and m.status = 'active'
where up.manager_id is distinct from sqlc.narg(skip)::uuid order by up.depth limit 1;

-- name: PortalPeople :many
select id::text as key, display_name as name from members
where status = 'active' and member_type = 'standard' and display_name ilike sqlc.arg(pattern)
  and (id <> sqlc.arg(member_id)::uuid or request_opener_may_sign())
order by display_name limit 20;
