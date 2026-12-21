-- name: TypeFieldDefs :many
select f.id, f.key, f.name, f.data_type, f.is_multi, f.option_set_id, tf.required,
    f.settings, f.default_value, f.help, f.archived, tf.section, tf.visible_when, tf.required_from, tf.editable_until, tf.ordinal
from type_fields tf join field_defs f on f.tenant_id = tf.tenant_id and f.id = tf.field_id
where tf.type_id = @type_id::uuid and tf.space_id is null
order by tf.ordinal, f.name;

-- name: OptionsOfSets :many
select option_set_id::uuid as option_set_id, id, name, coalesce(color, '') as color, archived, labels from options
where option_set_id = any(@set_ids::uuid[]) order by option_set_id, ordinal, lower(name);

-- name: FieldNameByKey :one
select name from field_defs where key = @key::text order by archived limit 1;

-- name: MemberRefLabels :many
select id, display_name as label from members where id::text = any(@ids::text[]);

-- name: GroupRefLabels :many
select id, name as label from groups where id::text = any(@ids::text[]);

-- name: ElementRefLabels :many
select e.id, e.title as label, coalesce(e.ref, '') as ref_key, t.key as type_key from elements e
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
where e.id::text = any(@ids::text[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: ReferenceFieldKinds :many
select key, data_type from field_defs where data_type in ('element', 'group');

-- name: TenantBaseCurrency :one
select base_currency from tenants where id = app_tenant();

-- name: ActiveOptionByNameOrID :one
select id from options where option_set_id = @option_set_id::uuid and not archived
    and (id::text = @ref::text or lower(name) = lower(@ref::text));

-- name: MemberRefCheck :one
select exists (select 1 from members where id::text = @member::text and status = 'active') as found,
    (@group_name::text = '' or exists (select 1 from groups g, lateral group_effective_members(g.id) gm(member_id)
        where gm.member_id::text = @member::text and lower(g.name) = lower(@group_name::text)))::boolean as in_group;

-- name: GroupByIDOrName :one
select id, name from groups where id::text = @ref::text or lower(name) = lower(@ref::text)
order by (id::text = @ref::text) desc limit 1;

-- name: ElementByKey :one
select e.id, t.key as type_key from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
where e.id = element_ref_id(@ref::text) and e.deleted_at is null and not e.is_draft;

-- name: ElementByID :one
select e.id, t.key as type_key from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
where e.id = @id::uuid and e.deleted_at is null and not e.is_draft;

-- name: DeleteElementValues :exec
delete from element_values where element_id = @element_id::uuid and field_id = any(@field_ids::uuid[]);

-- name: InsertElementValue :batchexec
insert into element_values (tenant_id, element_id, field_id, ord, v_text, v_num, v_ts, v_ref)
values (app_tenant(), @element_id::uuid, @field_id::uuid, @ord, sqlc.narg(v_text), sqlc.narg(v_num), sqlc.narg(v_ts), sqlc.narg(v_ref));
