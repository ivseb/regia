-- name: HasType :one
select exists (select 1 from element_types where key = $1);

-- name: CreateStateSet :exec
insert into option_sets (tenant_id, id, name, kind)
values (app_tenant(), $1, 'Ciclo di vita della domanda', 'state');

-- name: CreateType :exec
insert into element_types (tenant_id, id, key, name, module, extension, state_set_id, is_system, portal_enabled)
values (app_tenant(), $1, $2, 'Richiesta', 'strategy', 'demand', $3, true, true);

-- name: CreateUrgencySet :exec
insert into option_sets (tenant_id, id, name) values (app_tenant(), $1, 'Urgenza');

-- name: CreateOption :exec
insert into options (tenant_id, id, option_set_id, name, ordinal) values (app_tenant(), $1, $2, $3, $4);

-- name: CreateField :exec
insert into field_defs (tenant_id, id, key, name, data_type, option_set_id, help, settings)
values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(name), sqlc.arg(data_type), sqlc.arg(option_set_id), sqlc.arg(help), sqlc.arg(settings)::jsonb);

-- name: AttachField :exec
insert into type_fields (tenant_id, id, type_id, field_id, ordinal) values (app_tenant(), $1, $2, $3, $4);

-- name: CreateSpace :exec
insert into spaces (tenant_id, id, key, name, kind, lead_id)
values (app_tenant(), $1, $2, 'Demand', 'portfolio', $3);

-- name: AttachType :exec
insert into space_types (tenant_id, space_id, type_id) values (app_tenant(), $1, $2);

-- name: CreateRole :exec
insert into roles (tenant_id, id, key, name, capabilities, scopes)
values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(name), sqlc.arg(capabilities)::jsonb, '{object}')
on conflict do nothing;

-- name: SetRoleScope :exec
update roles set capabilities = sqlc.arg(capabilities)::jsonb, scopes = array(select distinct unnest(scopes || '{object}')) where key = sqlc.arg(key);

-- name: CreateGroup :execrows
insert into groups (tenant_id, id, name) values (app_tenant(), $1, $2) on conflict do nothing;

-- name: AssignGroupRole :exec
insert into role_assignments (tenant_id, role_id, group_id)
select app_tenant(), r.id, sqlc.arg(group_id)::uuid from roles r where r.key = sqlc.arg(role_key)::text
on conflict do nothing;

-- name: AddGroupMember :exec
insert into group_members (tenant_id, group_id, member_id) values (app_tenant(), $1, $2);

-- name: CreateCommittee :exec
insert into governance_bodies (tenant_id, id, name, kind, chair_id)
values (app_tenant(), $1, 'Comitato investimenti', 'investment_committee', $2);

-- name: AddCommitteeMember :exec
insert into governance_body_members (tenant_id, body_id, member_id) values (app_tenant(), $1, $2);

-- name: CreatePolicy :exec
insert into approval_policies (tenant_id, id, name, type_id, stage, rules)
values (app_tenant(), $1, 'Approvazione dello stage-gate', $2, $3, $4);

-- name: TypeProcess :one
select t.id, exists (select 1 from process_definitions p where p.type_id = t.id) as has_process
from element_types t where t.key = $1;

-- name: EnsureCompliance :exec
insert into groups (tenant_id, id, name) values (app_tenant(), $1, 'Compliance') on conflict do nothing;

-- name: PublishedVersion :one
select id from process_versions where process_id = $1 and status = 'published';

-- name: AssignVersion :exec
update elements set process_version_id = $2 where type_id = $1 and process_version_id is null;

-- name: DetachWorkflow :exec
update element_types set workflow_id = null where id = $1;
