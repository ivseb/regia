-- name: GovernanceBodyKinds :many
select distinct kind from governance_bodies where not archived and kind <> 'other' order by kind;

-- name: ObjectRoleExists :one
select exists (select 1 from roles where key = sqlc.arg(key)::text and 'object' = any(scopes))::boolean as found;

-- name: InsertObjectRole :exec
insert into roles (tenant_id, id, key, name, capabilities, scopes) values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(key)::text, sqlc.arg(name)::text, sqlc.arg(capabilities)::jsonb, '{object}')
on conflict do nothing;

-- name: AddProjectRole :exec
insert into project_roles (tenant_id, role_id, required, inherit_from_request, ordinal)
select app_tenant(), id, false, false, coalesce((select max(ordinal) + 1 from project_roles), 0) from roles where key = sqlc.arg(key)::text
on conflict do nothing;

-- name: AddReviewOwner :exec
-- Chi compila le valutazioni del progetto e delle sue applicazioni: il ruolo nuovo subito dopo quello indicato, che resta il primo.
update review_types
set owner_roles = array_cat(
  array_append(owner_roles[:array_position(owner_roles, sqlc.arg(after)::text)], sqlc.arg(role)::text),
  owner_roles[array_position(owner_roles, sqlc.arg(after)::text) + 1:])
where scope in ('project', 'work_package') and sqlc.arg(after)::text = any (owner_roles) and not sqlc.arg(role)::text = any (owner_roles);

-- name: ElementTypeID :one
select id::text as id from element_types where key = sqlc.arg(key)::text;

-- name: FieldDefID :one
select id::text as id from field_defs where key = sqlc.arg(key)::text;

-- name: FieldDefExists :one
select exists (select 1 from field_defs where key = sqlc.arg(key)::text)::boolean as found;

-- name: InsertMarkdownField :exec
insert into field_defs (tenant_id, id, key, name, data_type, help, settings) values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(key)::text, sqlc.arg(name)::text, 'text', sqlc.arg(help)::text, sqlc.arg(settings)::jsonb);

-- name: MarkFieldMarkdown :exec
update field_defs set settings = settings || '{"markdown": true}'::jsonb where id = sqlc.arg(id)::uuid and coalesce(settings->>'markdown', '') <> 'true';

-- name: AddTypeField :exec
insert into type_fields (tenant_id, id, type_id, field_id, ordinal)
select app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(type_id)::uuid, sqlc.arg(field_id)::uuid, coalesce((select max(ordinal) + 1 from type_fields where type_id = sqlc.arg(type_id)::uuid), 0)
where not exists (select 1 from type_fields where type_id = sqlc.arg(type_id)::uuid and field_id = sqlc.arg(field_id)::uuid and space_id is null);

-- name: BudgetPolicyExists :one
select exists (select 1 from approval_policies p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
	where t.key = sqlc.arg(type_key)::text and lower(p.stage) = lower(sqlc.arg(stage)::text))::boolean as found;

-- name: CloneBudgetPolicy :execrows
insert into approval_policies (tenant_id, id, name, type_id, stage, rules, active)
select p.tenant_id, gen_random_uuid(), sqlc.arg(name)::text, p.type_id, sqlc.arg(new_stage)::text, jsonb_set(p.rules, '{outcomes}', sqlc.arg(outcomes)::jsonb), true
from approval_policies p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
where t.key = sqlc.arg(type_key)::text and p.stage = sqlc.arg(source_stage)::text and p.active order by p.name limit 1;

-- name: TwinBudgetRules :one
select jsonb_set(p.rules, '{outcomes}', sqlc.arg(outcomes)::jsonb)::jsonb as rules
from approval_policies p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
where t.key = sqlc.arg(type_key)::text and p.stage = sqlc.arg(source_stage)::text and p.active order by p.name limit 1;

-- name: InsertDefaultBudgetPolicy :exec
insert into approval_policies (tenant_id, id, name, type_id, stage, rules)
select app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(name)::text, id, sqlc.arg(stage)::text, sqlc.arg(rules)::jsonb from element_types where key = sqlc.arg(type_key)::text;

-- name: WorkPackageReviewTypes :many
select key, name from review_types where scope = 'work_package' and not archived order by key;

-- name: PageTemplateBody :one
select body from kb_templates where key = sqlc.arg(key)::text and space_id is null;

-- name: InsertPageTemplate :exec
insert into kb_templates (tenant_id, id, space_id, key, name, description, body, controlled, ordinal)
values (app_tenant(), sqlc.arg(id)::uuid, null, sqlc.arg(key)::text, sqlc.arg(name)::text, sqlc.arg(description)::text, sqlc.arg(body)::text, false, (select coalesce(max(ordinal), 0) + 10 from kb_templates where space_id is null));

-- name: DefaultPlanTemplate :one
select default_template from project_settings limit 1;
