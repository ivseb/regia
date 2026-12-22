-- name: CreateSpace :exec
insert into spaces (tenant_id, id, key, name, kind, lead_id) values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(name), 'compliance', sqlc.narg(lead_id))
on conflict (tenant_id, key) do nothing;

-- name: ElementTypeID :one
select id from element_types where key = sqlc.arg(key);

-- name: CreateElementType :exec
insert into element_types (tenant_id, id, key, name, module, extension, is_system) values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(name), 'devsecops', 'security_test', true);

-- name: AllowTypeInSpace :exec
insert into space_types (tenant_id, space_id, type_id)
select app_tenant(), s.id, sqlc.arg(type_id) from spaces s where s.key = sqlc.arg(space_key) on conflict do nothing;

-- name: CreateRole :exec
insert into roles (tenant_id, id, key, name, capabilities, scopes) values (app_tenant(), sqlc.arg(id), sqlc.arg(key)::text, sqlc.arg(name), '{}', '{object}') on conflict do nothing;

-- name: AllowRoleOnElements :exec
-- Se la chiave esiste già come ruolo di sistema, il ruolo diventa assegnabile anche sugli elementi.
update roles set scopes = array(select distinct unnest(scopes || '{object}')) where key = sqlc.arg(key)::text;

-- name: CreateDefaultSettings :exec
insert into sectest_settings (tenant_id, checklist_template) values (app_tenant(), sqlc.arg(checklist_template)) on conflict do nothing;

-- name: HasProcessOfType :one
select exists (select 1 from process_definitions p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
  where t.key = sqlc.arg(type_key));

-- name: ModuleReady :one
select (exists (select 1 from element_types where key = sqlc.arg(type_key)::text)
  and exists (select 1 from sectest_settings) and exists (select 1 from spaces where key = sqlc.arg(space_key)::text))::bool;
