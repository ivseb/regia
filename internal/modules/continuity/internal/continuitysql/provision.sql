-- name: SpaceExists :one
select exists (select 1 from spaces where key = sqlc.arg(key)::text)::bool as found;

-- name: ElementTypeID :one
select id from element_types where key = sqlc.arg(key);

-- name: InsertElementType :exec
insert into element_types (tenant_id, id, key, name, module, extension, is_system) values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(name), 'architecture', sqlc.arg(extension), true);

-- name: AllowTypeInSpace :exec
insert into space_types (tenant_id, space_id, type_id)
select app_tenant(), s.id, sqlc.arg(type_id) from spaces s where s.key = sqlc.arg(space_key) on conflict do nothing;

-- name: InsertPlanRelationType :exec
-- Piani di continuità: pagina → capability o applicazione; non propaga impatti.
insert into relation_types (tenant_id, id, key, outward_name, inward_name, is_system, impact_direction, source_type_ids, target_type_ids)
values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(outward_name), sqlc.arg(inward_name), true, 'none',
  (select array_agg(id) from element_types where key = sqlc.arg(page_type)::text),
  (select array_agg(id) from element_types where key in (sqlc.arg(capability_type)::text, sqlc.arg(application_type)::text)))
on conflict do nothing;

-- name: InsertRole :exec
insert into roles (tenant_id, id, key, name, permissions) values (app_tenant(), sqlc.arg(id), sqlc.arg(key)::text, sqlc.arg(name), sqlc.arg(permissions))
on conflict (tenant_id, key) where key is not null do nothing;

-- name: HasProcessOfType :one
select exists (select 1 from process_definitions p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
  where t.key = sqlc.arg(type_key)::text)::bool as found;

-- name: LinkPlan :exec
insert into relations (tenant_id, id, type_id, source_id, target_id, created_by)
select app_tenant(), sqlc.arg(id), rt.id, sqlc.arg(page_id), sqlc.arg(target_id), sqlc.narg(created_by) from relation_types rt where rt.key = sqlc.arg(relation_key)::text
on conflict do nothing;

-- name: UnlinkPlan :exec
delete from relations r using relation_types rt where rt.tenant_id = r.tenant_id and rt.id = r.type_id
  and rt.key = sqlc.arg(relation_key)::text and r.source_id = sqlc.arg(page_id) and r.target_id = sqlc.arg(target_id);
