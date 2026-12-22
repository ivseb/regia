-- name: SpaceByKey :one
select id from spaces where key = $1;

-- name: CreateArchitectureSpace :exec
insert into spaces (tenant_id, id, key, name, kind, lead_id) values (app_tenant(), sqlc.arg(id), sqlc.arg(key), 'Architettura', 'architecture', sqlc.arg(lead_id)::uuid);

-- name: ElementTypeByKey :one
select id from element_types where key = $1;

-- name: CreateElementType :exec
insert into element_types (tenant_id, id, key, name, module, extension, is_system) values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(name), sqlc.arg(module), sqlc.arg(extension)::text, true);

-- name: LinkSpaceType :exec
insert into space_types (tenant_id, space_id, type_id)
select app_tenant(), s.id, sqlc.arg(type_id)::uuid from spaces s where s.key = sqlc.arg(space_key) on conflict do nothing;

-- name: CreateRelationType :exec
insert into relation_types (tenant_id, id, key, outward_name, inward_name, is_system)
values (app_tenant(), $1, $2, $3, $4, true) on conflict do nothing;

-- name: CreateObjectRole :exec
insert into roles (tenant_id, id, key, name, capabilities, scopes) values (app_tenant(), sqlc.arg(id), sqlc.arg(key)::text, sqlc.arg(name), '{}', '{object}') on conflict do nothing;

-- name: AllowRoleOnObjects :exec
update roles set scopes = array(select distinct unnest(scopes || '{object}')) where key = sqlc.arg(key)::text;

-- name: CreateDemandGroup :exec
insert into groups (tenant_id, id, name) values (app_tenant(), $1, 'Demand management') on conflict do nothing;

-- name: TypeHasProcess :one
select exists (select 1 from process_definitions p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
where t.key = $1);
