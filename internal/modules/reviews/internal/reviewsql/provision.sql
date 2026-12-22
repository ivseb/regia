-- name: InsertGroup :exec
insert into groups (tenant_id, id, name) values (app_tenant(), $1, $2) on conflict do nothing;

-- name: UnitIDByCode :one
select id::text from org_units where code = sqlc.arg(code)::text and kind <> 'supplier';

-- name: AdoptUnitByName :one
update org_units set code = sqlc.arg(code)::text where id = (select id from org_units where kind in ('team', 'department')
  and lower(name) = lower(sqlc.arg(name)::text) and code is null order by (kind = 'team') desc, archived, created_at limit 1) returning id::text;

-- name: InsertDepartment :exec
insert into org_units (tenant_id, id, name, kind, code) values (app_tenant(), $1, $2, 'department', sqlc.arg(code)::text);

-- name: AddUnitMembersFromGroup :exec
insert into unit_members (tenant_id, unit_id, member_id)
select app_tenant(), sqlc.arg(unit_id)::uuid, g.member_id from groups gr, group_effective_members(gr.id) g(member_id)
join members m on m.id = g.member_id and m.member_type <> 'supplier'
where lower(gr.name) = lower(sqlc.arg(group_name)::text) on conflict do nothing;

-- name: ReviewElementTypeID :one
select id from element_types where key = $1;

-- name: InsertReviewElementType :exec
insert into element_types (tenant_id, id, key, name, module, extension, is_system) values (app_tenant(), $1, $2, 'Valutazione', 'strategy', 'review', true);

-- name: InsertSpaceType :exec
insert into space_types (tenant_id, space_id, type_id)
select app_tenant(), s.id, sqlc.arg(type_id)::uuid from spaces s where s.key = sqlc.arg(space_key)::text on conflict do nothing;

-- name: InsertObjectRole :exec
insert into roles (tenant_id, id, key, name, capabilities, scopes) values (app_tenant(), $1, sqlc.arg(key)::text, $3, '{}', '{object}') on conflict do nothing;

-- name: AllowRoleOnObjects :exec
update roles set scopes = array(select distinct unnest(scopes || '{object}')) where key = sqlc.arg(key)::text;

-- name: TypeHasProcess :one
select exists (select 1 from process_definitions where type_id = $1);

-- name: AnyReviewType :one
select exists (select 1 from review_types);

-- name: SetTeamManagers :exec
update org_units u set manager_id = sqlc.arg(manager_id)::uuid where u.manager_id is null and u.kind in ('team', 'department')
  and exists (select 1 from review_types y where y.tenant_id = u.tenant_id and y.unit_id = u.id);

-- name: PublishedProcessRules :many
select p.key, p.name, et.name as item_type, v.definition
from process_definitions p
join process_versions v on v.process_id = p.id and v.status = 'published'
join element_types et on et.id = p.type_id
where not p.archived order by p.name;

-- name: ProcessHasDraft :one
select exists (select 1 from process_versions v join process_definitions p on p.id = v.process_id
  where p.key = $1 and v.status = 'draft');
