-- name: CreateCapabilityType :exec
insert into element_types (tenant_id, id, key, name, module, extension, is_system)
values (app_tenant(), $1, $2, 'Capability di business', 'architecture', 'capability', true);

-- name: CreateEARelationType :exec
insert into relation_types (tenant_id, id, key, outward_name, inward_name, source_type_ids, target_type_ids,
	attrs_schema, impact_direction, ea_category, is_system)
values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(outward_name), sqlc.arg(inward_name),
	(select array_agg(id) from element_types where key = any(sqlc.arg(sources)::text[])), (select array_agg(id) from element_types where key = any(sqlc.arg(targets)::text[])),
	sqlc.narg(schema)::jsonb, sqlc.arg(direction), sqlc.arg(category), true)
on conflict do nothing;

-- name: CategorizeCompositionTypes :exec
update relation_types set ea_category = 'composition' where key in ('composed_of', 'uses') and ea_category is null;

-- name: CategorizeDependencyType :exec
update relation_types set ea_category = 'dependency', attrs_schema = coalesce(attrs_schema, sqlc.arg(schema)::jsonb)
where key = 'depends_on' and ea_category is null;

-- name: CreateEASettings :exec
insert into ea_settings (tenant_id) values (app_tenant()) on conflict do nothing;

-- name: EASettings :one
select node_types, eol_warning_days, duplicate_min from ea_settings;

-- name: SaveEASettings :exec
insert into ea_settings (tenant_id, node_types, eol_warning_days, duplicate_min, updated_at)
values (app_tenant(), $1, $2, $3, now())
on conflict (tenant_id) do update set node_types = excluded.node_types, eol_warning_days = excluded.eol_warning_days,
	duplicate_min = excluded.duplicate_min, updated_at = now();

-- name: ResolveNodeByID :many
select e.id, coalesce(e.ref, '')::text as ref, e.title, t.id as type_id, t.key as type_key, t.name as type_name
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
	and (sqlc.narg(types)::text[] is null or t.key = any(sqlc.narg(types)::text[])) and e.id = sqlc.arg(id)::uuid limit 3;

-- name: ResolveNodeByKey :many
select e.id, coalesce(e.ref, '')::text as ref, e.title, t.id as type_id, t.key as type_key, t.name as type_name
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
	and (sqlc.narg(types)::text[] is null or t.key = any(sqlc.narg(types)::text[])) and e.id = (select element_ref_id(sqlc.arg(ref)::text)) limit 3;

-- name: ResolveNodeByCode :many
select e.id, coalesce(e.ref, '')::text as ref, e.title, t.id as type_id, t.key as type_key, t.name as type_name
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
	and (sqlc.narg(types)::text[] is null or t.key = any(sqlc.narg(types)::text[]))
	and (exists (select 1 from ext_application a where a.tenant_id = e.tenant_id and a.element_id = e.id and lower(a.code) = sqlc.arg(code)::text)
		or exists (select 1 from ext_capability c where c.tenant_id = e.tenant_id and c.element_id = e.id and lower(c.code) = sqlc.arg(code)::text)) limit 3;

-- name: ResolveNodeByTitleOrCode :many
select e.id, coalesce(e.ref, '')::text as ref, e.title, t.id as type_id, t.key as type_key, t.name as type_name
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
	and (sqlc.narg(types)::text[] is null or t.key = any(sqlc.narg(types)::text[]))
	and (lower(e.title) = sqlc.arg(value)::text or (exists (select 1 from ext_application a where a.tenant_id = e.tenant_id and a.element_id = e.id and lower(a.code) = sqlc.arg(value)::text)
		or exists (select 1 from ext_capability c where c.tenant_id = e.tenant_id and c.element_id = e.id and lower(c.code) = sqlc.arg(value)::text))) limit 3;

-- name: TypeKeys :many
select key from element_types where id = any(sqlc.arg(ids)::uuid[]) order by key;
