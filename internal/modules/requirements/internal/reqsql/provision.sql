-- name: ElementTypeID :one
select id::text from element_types where key = $1;

-- name: InsertElementType :exec
insert into element_types (tenant_id, id, key, name, module, extension, is_system) values (app_tenant(), $1, $2, $3, 'strategy', sqlc.arg(extension)::text, true);

-- name: AddSpaceType :exec
insert into space_types (tenant_id, space_id, type_id)
select app_tenant(), s.id, sqlc.arg(type_id)::uuid from spaces s where s.key = sqlc.arg(space_key)::text on conflict do nothing;

-- name: InsertObjectRole :exec
insert into roles (tenant_id, id, key, name, capabilities, scopes) values (app_tenant(), $1, sqlc.arg(key)::text, $2, '{}', '{object}') on conflict do nothing;

-- name: AddObjectScope :exec
update roles set scopes = array(select distinct unnest(scopes || '{object}')) where key = sqlc.arg(key)::text;

-- name: InsertOriginRelationType :exec
insert into relation_types (tenant_id, id, key, outward_name, inward_name, is_system)
values (app_tenant(), $1, $2, 'nasce da', 'ha generato', true) on conflict do nothing;

-- name: ProcessExistsForType :one
select exists (select 1 from process_definitions p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
	where t.key = $1);

-- name: RequirementsConfigured :one
select (exists (select 1 from requirement_catalogs) or exists (select 1 from requirement_settings))::bool;

-- name: AnyCatalog :one
select exists (select 1 from requirement_catalogs);
