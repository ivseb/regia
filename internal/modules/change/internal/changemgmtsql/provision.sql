-- name: LockTenant :exec
select pg_advisory_xact_lock(hashtextextended('change/' || sqlc.arg(what)::text || '/' || app_tenant()::text, 23));

-- name: IsReady :one
select (exists (select 1 from element_types where key = $1) and exists (select 1 from change_settings))::boolean;

-- name: SpaceID :one
select id from spaces where key = $1;

-- name: InsertSpace :exec
insert into spaces (tenant_id, id, key, name, kind, lead_id) values (app_tenant(), $1, $2, 'Change', 'service', sqlc.narg(lead_id));

-- name: TypeID :one
select id from element_types where key = $1;

-- name: InsertType :exec
insert into element_types (tenant_id, id, key, name, plural_name, module, is_system) values (app_tenant(), $1, $2, 'Change', 'Change', 'devsecops', true);

-- name: LinkSpaceType :exec
insert into space_types (tenant_id, space_id, type_id) values (app_tenant(), $1, $2) on conflict do nothing;

-- name: InsertRole :exec
insert into roles (tenant_id, id, key, name, capabilities, scopes) values (app_tenant(), $1, $2, $3, '{}', '{object}') on conflict do nothing;

-- name: AllowObjectScope :exec
update roles set scopes = array(select distinct unnest(scopes || '{object}')) where key = $1;

-- name: InsertConcernsRelation :exec
insert into relation_types (tenant_id, id, key, outward_name, inward_name, is_system)
values (app_tenant(), $1, $2, 'riguarda', 'è toccata dal change', true) on conflict do nothing;

-- name: InsertSettings :exec
insert into change_settings (tenant_id, verification_template) values (app_tenant(), $1) on conflict do nothing;

-- name: HasProcessForType :one
select exists (select 1 from process_definitions p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
where t.key = $1);

-- name: HasFieldDef :one
select exists (select 1 from field_defs where key = $1);

-- name: HasPolicy :one
select exists (select 1 from approval_policies p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
where t.key = sqlc.arg(type_key) and p.stage = sqlc.arg(stage));

-- name: InsertPolicy :exec
insert into approval_policies (tenant_id, id, name, type_id, stage, rules)
select app_tenant(), sqlc.arg(id), sqlc.arg(name), id, sqlc.arg(stage), sqlc.arg(rules)::jsonb from element_types where key = sqlc.arg(type_key);

-- name: ChangesWithoutElement :many
select c.id::text from changes c where c.kind = 'change' and c.element_id is null order by c.created_at, c.number;
