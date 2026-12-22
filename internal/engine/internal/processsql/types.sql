-- name: LoadElementType :one
select t.id, t.key, t.name, t.module, t.state_set_id, w.definition as workflow_definition, coalesce(t.ref_prefix, '')::text as ref_prefix,
       coalesce(p.id::text, '')::text as process_id, coalesce(p.key, '')::text as process_key, coalesce(p.name, '')::text as process_name,
       coalesce(p.version_id::text, '')::text as process_version_id, coalesce(p.number, 0)::int as process_number
from element_types t
left join workflows w on w.tenant_id = t.tenant_id and w.id = t.workflow_id
left join lateral (
    select pd.id, pd.key, pd.name, v.id as version_id, v.number
    from process_definitions pd
    join process_versions v on v.tenant_id = pd.tenant_id and v.process_id = pd.id and v.status = 'published'
    where pd.tenant_id = t.tenant_id and pd.type_id = t.id and not pd.archived
    order by pd.priority, pd.key limit 1) p on true
where t.key = sqlc.narg(key)::text or t.id = sqlc.narg(id)::uuid;

-- name: StateOptionsOfSet :many
select id, name, coalesce(category, 'todo')::text as category, coalesce(color, '')::text as color, false as off_path, labels
from options
where option_set_id = @option_set_id::uuid and not archived order by ordinal;

-- name: ElementTypeModule :one
select module from element_types where id = @id::uuid;

-- name: ElementTypeKeyByIDText :one
select key from element_types where id::text = @id::text;

-- name: ElementTypeStateSet :one
select state_set_id from element_types where id = @id::uuid;

-- name: SetElementTypeStateSet :exec
update element_types set state_set_id = @state_set_id::uuid where id = @id::uuid;

-- name: InsertStateOptionSet :exec
insert into option_sets (tenant_id, id, name, kind) values (app_tenant(), @id::uuid, 'Fasi', 'state');

-- name: UpdateStateOption :execrows
update options set ordinal = @ordinal::int, category = @category::text, color = coalesce(sqlc.narg(color)::text, color), archived = false, labels = @labels::jsonb
where option_set_id = @option_set_id::uuid and lower(name) = lower(@name::text);

-- name: InsertStateOption :exec
insert into options (tenant_id, id, option_set_id, name, color, ordinal, category, labels)
values (app_tenant(), @id::uuid, @option_set_id::uuid, @name::text, sqlc.narg(color)::text, @ordinal::int, @category::text, @labels::jsonb);

-- name: WriteElementState :exec
update elements set state_id = @state_id::uuid, version = version + 1, updated_by = sqlc.narg(updated_by)::uuid,
    resolved_at = case when @resolved::boolean then coalesce(resolved_at, now()) else null end
where id = @id::uuid;

-- name: ListElementTypeCatalog :many
select t.key, t.name, t.module, (select count(*) from process_definitions p where p.type_id = t.id and not p.archived) as processes
from element_types t order by t.name;
