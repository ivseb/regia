-- name: InsertSpace :exec
insert into spaces (tenant_id, id, key, name, kind, lead_id) values (app_tenant(), $1, $2, $3, $4, $5)
on conflict (tenant_id, key) do nothing;

-- name: ElementTypeID :one
select id from element_types where key = $1;

-- name: InsertElementType :exec
insert into element_types (tenant_id, id, key, name, module, extension, is_system) values (app_tenant(), $1, $2, $3, 'grc', $4, true);

-- name: LinkSpaceType :exec
insert into space_types (tenant_id, space_id, type_id)
select app_tenant(), s.id, sqlc.arg(type_id) from spaces s where s.key = sqlc.arg(space_key) on conflict do nothing;

-- name: LinkSpaceTypeByKey :exec
insert into space_types (tenant_id, space_id, type_id)
select app_tenant(), s.id, t.id from spaces s, element_types t where s.key = sqlc.arg(space_key) and t.key = sqlc.arg(type_key) on conflict do nothing;

-- name: InsertObjectRole :exec
insert into roles (tenant_id, id, key, name, capabilities, scopes) values (app_tenant(), $1, $2, $3, '{}', '{object}') on conflict do nothing;

-- name: AllowObjectScope :exec
update roles set scopes = array(select distinct unnest(scopes || '{object}')) where key = sqlc.arg(key)::text;

-- name: InsertGroup :exec
insert into groups (tenant_id, id, name) values (app_tenant(), $1, $2) on conflict do nothing;

-- name: InsertRelationType :exec
insert into relation_types (tenant_id, id, key, outward_name, inward_name, is_system)
values (app_tenant(), $1, $2, $3, $4, true) on conflict do nothing;

-- name: HasProcessForType :one
select exists (select 1 from process_definitions p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
where t.key = $1);

-- name: HasRiskConfiguration :one
select (exists (select 1 from risk_matrices) or exists (select 1 from incident_schemes))::boolean;
