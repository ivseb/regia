-- name: ProvisionSpace :exec
insert into spaces (tenant_id, id, key, name, kind, lead_id) values (app_tenant(), sqlc.arg(id), sqlc.arg(key), 'Conformità', 'compliance', sqlc.arg(lead_id))
on conflict do nothing;

-- name: ElementTypeID :one
select id from element_types where key = sqlc.arg(key);

-- name: ProvisionElementType :exec
insert into element_types (tenant_id, id, key, name, module, extension, is_system)
values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(name), 'grc', sqlc.arg(key), true);

-- name: ProvisionSpaceType :exec
insert into space_types (tenant_id, space_id, type_id)
select app_tenant(), s.id, sqlc.arg(type_id) from spaces s where s.key = sqlc.arg(space_key) on conflict do nothing;

-- name: ProvisionRole :exec
insert into roles (tenant_id, id, key, name, capabilities, scopes) values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(name), '{}', '{object}') on conflict do nothing;

-- name: AllowRoleOnObjects :exec
update roles set scopes = array(select distinct unnest(scopes || '{object}')) where key = sqlc.arg(key);

-- name: ProvisionGroup :exec
insert into groups (tenant_id, id, name) values (app_tenant(), sqlc.arg(id), sqlc.arg(name)) on conflict do nothing;

-- name: ProvisionSettings :exec
insert into grc_settings (tenant_id) values (app_tenant()) on conflict do nothing;

-- name: ExtendAuditorRole :exec
update roles set permissions = permissions || array['grc.read'] where key = 'auditor'
and permissions @> array['element.read','audit.read'] and cardinality(permissions) = 2;

-- name: ControlProcessExists :one
select exists (select 1 from process_definitions p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
where t.key = sqlc.arg(type_key));

-- name: RecomputeTenants :many
select distinct tenant_id::text from grc_applicability_rules where active;
