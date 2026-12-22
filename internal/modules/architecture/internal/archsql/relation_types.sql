-- Le due letture dei tipi di relazione hanno lo stesso elenco di colonne: sqlc non compone frammenti.

-- name: ListRelationTypes :many
select rt.id, rt.key, rt.outward_name, rt.inward_name, coalesce(rt.ea_category, '')::text as category, rt.impact_direction,
	rt.source_type_ids::text[] as source_type_ids, rt.target_type_ids::text[] as target_type_ids, rt.attrs_schema, rt.is_system, rt.archived,
	(select count(*) from relations r where r.tenant_id = rt.tenant_id and r.type_id = rt.id) as relations
from relation_types rt
where rt.ea_category is not null order by rt.ea_category, rt.archived, rt.outward_name;

-- name: RelationTypeByKeyOrName :many
select rt.id, rt.key, rt.outward_name, rt.inward_name, coalesce(rt.ea_category, '')::text as category, rt.impact_direction,
	rt.source_type_ids::text[] as source_type_ids, rt.target_type_ids::text[] as target_type_ids, rt.attrs_schema, rt.is_system, rt.archived,
	(select count(*) from relations r where r.tenant_id = rt.tenant_id and r.type_id = rt.id) as relations
from relation_types rt
where rt.key = sqlc.arg(key)::text or (rt.ea_category is not null and (sqlc.arg(category)::text = '' or rt.ea_category = sqlc.arg(category)::text) and lower(rt.outward_name) = lower(sqlc.arg(key)::text))
order by rt.key = sqlc.arg(key)::text desc, rt.archived, rt.is_system desc, rt.key = 'uses_app' desc limit 1;

-- name: ElementTypeIDsByKey :many
select id, key from element_types where key = any(sqlc.arg(keys)::text[]);

-- name: ElementTypeNames :many
select name from element_types where id = any(sqlc.arg(ids)::uuid[]) order by name;

-- name: CreateRelationTypeFull :execrows
insert into relation_types (tenant_id, id, key, outward_name, inward_name, source_type_ids, target_type_ids,
	attrs_schema, impact_direction, ea_category)
values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(outward_name), sqlc.arg(inward_name), sqlc.narg(source_ids)::uuid[], sqlc.narg(target_ids)::uuid[],
	sqlc.narg(schema)::jsonb, sqlc.arg(direction), sqlc.arg(category)) on conflict do nothing;

-- name: CountRelationsOutsideTypes :one
select count(*) from relations r
join elements s on (s.confidential_root_id is null or conf_viewer_ok(s.confidential_root_id)) and s.tenant_id = r.tenant_id and s.id = r.source_id
join elements t on (t.confidential_root_id is null or conf_viewer_ok(t.confidential_root_id)) and t.tenant_id = r.tenant_id and t.id = r.target_id
where r.type_id = sqlc.arg(type_id) and ((sqlc.narg(source_ids)::uuid[] is not null and not s.type_id = any(sqlc.narg(source_ids)::uuid[]))
	or (sqlc.narg(target_ids)::uuid[] is not null and not t.type_id = any(sqlc.narg(target_ids)::uuid[])));

-- name: UpdateRelationType :exec
update relation_types set
	outward_name = coalesce(sqlc.narg(outward_name)::text, outward_name), inward_name = coalesce(sqlc.narg(inward_name)::text, inward_name),
	ea_category = coalesce(sqlc.narg(category)::text, ea_category), impact_direction = coalesce(sqlc.narg(direction)::text, impact_direction),
	source_type_ids = sqlc.narg(source_ids)::uuid[], target_type_ids = sqlc.narg(target_ids)::uuid[],
	attrs_schema = case when sqlc.narg(schema)::jsonb is null then attrs_schema else sqlc.narg(schema)::jsonb end,
	archived = coalesce(sqlc.narg(archived)::boolean, archived)
where id = sqlc.arg(id);
