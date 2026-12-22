-- name: FieldDefByRef :one
select id, key, name, data_type, is_multi, is_system, archived, option_set_id, settings
from field_defs where id::text = @ref::text or key = @ref::text;

-- name: FieldDefByRefForUpdate :one
select id, key, name, data_type, is_multi, is_system, archived, option_set_id, settings
from field_defs where id::text = @ref::text or key = @ref::text for update;

-- name: FieldHasValues :one
select exists (select 1 from element_values where field_id = @field_id::uuid);

-- name: CountFieldElements :one
select count(distinct element_id) from element_values where field_id = @field_id::uuid;

-- name: ListFieldConfigs :many
select f.id, f.key, f.name, f.data_type, f.is_multi, f.help, f.default_value, f.settings, f.aliases,
       f.archived, f.is_system, f.option_set_id, coalesce(os.name, '') as option_set_name, f.updated_at,
       exists (select 1 from element_values v where v.field_id = f.id) as in_use
from field_defs f left join option_sets os on os.tenant_id = f.tenant_id and os.id = f.option_set_id
where @only_id::text = '' or f.id::text = @only_id::text
order by f.archived, lower(f.name);

-- name: FieldAliasOwner :one
select name from field_defs where id::text <> @field_id::text and (key = @alias::text or @alias::text = any(aliases)) limit 1;

-- name: FieldKeyTaken :one
select exists (select 1 from field_defs where key = @key::text or @key::text = any(aliases));

-- name: FieldKeyTakenByOther :one
select exists (select 1 from field_defs where id <> @id::uuid and (key = @key::text or @key::text = any(aliases)));

-- name: InsertFieldDef :exec
insert into field_defs (tenant_id, id, key, name, data_type, is_multi, option_set_id, settings, aliases, help)
values (app_tenant(), @id::uuid, @key::text, @name::text, @data_type::text, @is_multi::boolean, sqlc.narg(option_set_id)::uuid, @settings::jsonb, @aliases::text[], @help::text);

-- name: SetFieldDefault :exec
update field_defs set default_value = sqlc.narg(default_value)::jsonb where id = @id::uuid;

-- name: UpdateFieldDef :exec
update field_defs set
    key = @key::text, name = @name::text, is_multi = @is_multi::boolean, settings = @settings::jsonb, updated_at = now(),
    aliases = case when @set_aliases::boolean then @aliases::text[] else aliases end,
    help = case when @set_help::boolean then @help::text else help end,
    default_value = case when @set_default::boolean then sqlc.narg(default_value)::jsonb else default_value end,
    archived = case when @set_archived::boolean then @archived::boolean else archived end
where id = @id::uuid;

-- name: DeleteFieldDef :exec
delete from field_defs where id = @id::uuid;
