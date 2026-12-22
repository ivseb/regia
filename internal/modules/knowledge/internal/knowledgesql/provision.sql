-- name: PageTypeID :one
select id::text from element_types where key = sqlc.arg(key);

-- name: InsertPageType :exec
insert into element_types (tenant_id, id, key, name, module, is_system)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(key), 'Documento', 'knowledge', true);

-- name: InsertDocumentRole :exec
insert into roles (tenant_id, id, key, name, scopes) values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(key), sqlc.arg(name), '{object}')
on conflict do nothing;

-- name: InsertDocumentsRelation :exec
insert into relation_types (tenant_id, id, key, outward_name, inward_name, is_system)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(key), 'documenta', 'documentato da', true) on conflict do nothing;

-- name: AllowPageInSpaces :exec
insert into space_types (tenant_id, space_id, type_id)
select app_tenant(), s.id, sqlc.arg(type_id)::uuid from spaces s where s.kind = sqlc.arg(space_kind) on conflict do nothing;

-- name: HasReviewPolicy :one
select exists (select 1 from approval_policies where type_id = sqlc.arg(type_id)::uuid and lower(stage) = lower(sqlc.arg(stage)::text))::bool as present;

-- name: InsertReviewPolicy :exec
insert into approval_policies (tenant_id, id, name, type_id, stage, rules)
values (app_tenant(), sqlc.arg(id)::uuid, 'Approvazione dei documenti controllati', sqlc.arg(type_id)::uuid, sqlc.arg(stage), sqlc.arg(rules)::jsonb);

-- name: HasProcessDefinition :one
select exists (select 1 from process_definitions where type_id = sqlc.arg(type_id)::uuid)::bool as present;

-- name: InsertStarterTemplate :exec
insert into kb_templates (tenant_id, id, space_id, key, name, description, body, controlled, review_months, ordinal)
select app_tenant(), sqlc.arg(id)::uuid, null, sqlc.arg(key)::text, sqlc.arg(name)::text, sqlc.arg(description)::text, sqlc.arg(body)::text,
	sqlc.arg(controlled)::bool, sqlc.narg(review_months)::int, sqlc.arg(ordinal)::int
where not exists (select 1 from kb_templates where space_id is null and key = sqlc.arg(key)::text);
