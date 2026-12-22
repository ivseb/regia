-- name: ListTypeConfigs :many
select t.key, t.name, coalesce(t.plural_name, '') as plural_name, t.description, t.module, coalesce(t.icon, '') as icon, coalesce(t.color, '') as color,
       t.is_system, t.portal_enabled, t.labels, t.archived_at,
       (select count(*) from elements e where e.type_id = t.id and e.deleted_at is null and not e.is_draft)::int as elements,
       (select count(*) from type_fields tf join field_defs f on f.tenant_id = tf.tenant_id and f.id = tf.field_id
         where tf.type_id = t.id and tf.space_id is null and not f.archived)::int as fields,
       coalesce(p.key, '') as process_key, coalesce(p.name, '') as process_name, t.updated_at
from element_types t
left join lateral (select pd.key, pd.name from process_definitions pd
  where pd.tenant_id = t.tenant_id and pd.type_id = t.id and not pd.archived order by pd.priority, pd.key limit 1) p on true
order by t.module, lower(t.name);

-- name: TypeConfigByKey :one
select t.key, t.name, coalesce(t.plural_name, '') as plural_name, t.description, t.module, coalesce(t.icon, '') as icon, coalesce(t.color, '') as color,
       t.is_system, t.portal_enabled, t.labels, t.archived_at,
       (select count(*) from elements e where e.type_id = t.id and e.deleted_at is null and not e.is_draft)::int as elements,
       (select count(*) from type_fields tf join field_defs f on f.tenant_id = tf.tenant_id and f.id = tf.field_id
         where tf.type_id = t.id and tf.space_id is null and not f.archived)::int as fields,
       coalesce(p.key, '') as process_key, coalesce(p.name, '') as process_name, t.updated_at
from element_types t
left join lateral (select pd.key, pd.name from process_definitions pd
  where pd.tenant_id = t.tenant_id and pd.type_id = t.id and not pd.archived order by pd.priority, pd.key limit 1) p on true
where t.key = @key::text;

-- name: ListTypeNames :many
select key, name, coalesce(plural_name, '') as plural_name, module, coalesce(icon, '') as icon, coalesce(color, '') as color,
    portal_enabled, is_system, (archived_at is not null)::boolean as archived, labels from element_types order by module, lower(name);

-- name: LockElementType :one
select id, is_system from element_types where key = @key::text for update;

-- name: SetTypeName :exec
update element_types set name = @name::text, updated_at = now() where id = @id::uuid;

-- name: SetTypePluralName :exec
update element_types set plural_name = sqlc.narg(plural_name)::text, updated_at = now() where id = @id::uuid;

-- name: SetTypeDescription :exec
update element_types set description = @description::text, updated_at = now() where id = @id::uuid;

-- name: SetTypeIcon :exec
update element_types set icon = sqlc.narg(icon)::text, updated_at = now() where id = @id::uuid;

-- name: SetTypeColor :exec
update element_types set color = sqlc.narg(color)::text, updated_at = now() where id = @id::uuid;

-- name: SetTypePortalEnabled :exec
update element_types set portal_enabled = @portal_enabled::boolean, updated_at = now() where id = @id::uuid;

-- name: SetTypeLabels :exec
update element_types set labels = @labels::jsonb, updated_at = now() where id = @id::uuid;

-- name: CountTypeElements :one
select count(*)::int from elements where type_id = @type_id::uuid and deleted_at is null;

-- name: ArchiveType :exec
update element_types set archived_at = coalesce(archived_at, now()), updated_at = now() where id = @id::uuid;

-- name: RestoreType :exec
update element_types set archived_at = null, updated_at = now() where id = @id::uuid;

-- name: InsertElementType :exec
insert into element_types (tenant_id, id, key, name, plural_name, description, module, icon, color, is_system)
values (app_tenant(), @id::uuid, @key::text, @name::text, sqlc.narg(plural_name)::text, @description::text, @module::text, sqlc.narg(icon)::text, sqlc.narg(color)::text, false);

-- name: AllowTypeInTeamSpaces :exec
insert into space_types (tenant_id, space_id, type_id)
select app_tenant(), t.space_id, @type_id::uuid from org_units t where t.kind = 'team' and t.space_id is not null
on conflict do nothing;

-- name: AddTypeToBoardViews :exec
update views set settings = jsonb_set(settings, '{types}', (settings->'types') || to_jsonb(@type_key::text))
where system_key like 'board:%' and jsonb_typeof(settings->'types') = 'array' and jsonb_array_length(settings->'types') > 0
and not (settings->'types') ? @type_key::text;

-- name: AddTypeToBoardDrafts :exec
update board_drafts set settings = jsonb_set(settings, '{types}', (settings->'types') || to_jsonb(@type_key::text))
where true and jsonb_typeof(settings->'types') = 'array' and jsonb_array_length(settings->'types') > 0
and not (settings->'types') ? @type_key::text;

-- name: CopyTypeFields :exec
insert into type_fields (tenant_id, id, type_id, field_id, space_id, required, default_value, ordinal, is_private, show_in_list, condition)
select app_tenant(), gen_random_uuid(), @type_id::uuid, field_id, null, required, default_value, ordinal, is_private, show_in_list, condition
from type_fields where type_id = @source_id::uuid and space_id is null;

-- name: CopyTypeSpaces :exec
insert into space_types (tenant_id, space_id, type_id)
select app_tenant(), space_id, @type_id::uuid from space_types where type_id = @source_id::uuid on conflict do nothing;

-- name: ProcessKeyTaken :one
select exists (select 1 from process_definitions where key = @key::text);
