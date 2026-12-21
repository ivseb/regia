-- name: SpaceID :one
select id from spaces where key = $1;

-- name: CreateSpace :exec
insert into spaces (tenant_id, id, key, name, kind, lead_id) values (app_tenant(), $1, $2, 'Progetti', 'portfolio', $3);

-- name: TypeID :one
select id from element_types where key = $1;

-- name: CreateType :exec
insert into element_types (tenant_id, id, key, name, plural_name, module, is_system) values (app_tenant(), $1, $2, $3, $4, 'strategy', true);

-- name: AddType :exec
insert into space_types (tenant_id, space_id, type_id) values (app_tenant(), $1, $2) on conflict do nothing;

-- name: AddDependencyType :exec
insert into relation_types (tenant_id, id, key, outward_name, inward_name, is_system)
    values (app_tenant(), $1, 'depends_on', 'dipende da', 'è prerequisito di', true) on conflict do nothing;

-- name: CreateRole :exec
insert into roles (tenant_id, id, key, name, capabilities, scopes) values (app_tenant(), $1, $2, $3, $4, '{object}') on conflict do nothing;

-- name: ExtendRole :exec
update roles set scopes = array(select distinct unnest(scopes || '{object}')),
    capabilities = case when capabilities = '{}'::jsonb then @capabilities::jsonb else capabilities end where key = @role_key::text;

-- name: HasRoles :one
select exists (select 1 from project_roles);

-- name: EnsureSettings :exec
insert into project_settings (tenant_id) values (app_tenant()) on conflict do nothing;

-- name: HasPolicy :one
select exists (select 1 from approval_policies p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
    where t.key = $1 and p.stage = $2);

-- name: AddPolicy :exec
insert into approval_policies (tenant_id, id, name, type_id, stage, rules)
    select app_tenant(), @id::uuid, @name::text, id, @stage::text, @rules::jsonb from element_types where key = @type_key::text;

-- name: HasProcess :one
select exists (select 1 from process_definitions p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
    where t.key = $1);

-- name: HasField :one
select exists (select 1 from field_defs where key = 'tipo_intervento');

-- name: UnassignedRequests :many
select r.id::text from elements r
    join element_types t on t.tenant_id = r.tenant_id and t.id = r.type_id and t.key = $1
    where r.deleted_at is null and (r.confidential_root_id is null or conf_viewer_ok(r.confidential_root_id)) and not r.is_draft and not exists (select 1 from project_requests pr where pr.request_id = r.id)
    order by r.number;
