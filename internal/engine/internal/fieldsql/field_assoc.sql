-- name: ListFieldAssociations :many
select tf.field_id, t.id as type_id, t.key, t.name, tf.required, tf.required_from, tf.editable_until, tf.visible_when, tf.section, tf.ordinal,
    coalesce(c.roles, '{}')::text[] as correct_by
from type_fields tf join element_types t on t.tenant_id = tf.tenant_id and t.id = tf.type_id
join field_defs f on f.tenant_id = tf.tenant_id and f.id = tf.field_id
left join type_lock_corrections c on c.tenant_id = tf.tenant_id and c.type_id = tf.type_id and c.data_key = f.key
where tf.space_id is null and (@only_id::text = '' or tf.field_id::text = @only_id::text)
order by t.name, tf.ordinal;

-- name: TypeFieldAssociation :one
select id, editable_until from type_fields where type_id = @type_id::uuid and field_id = @field_id::uuid and space_id is null;

-- name: NextTypeFieldOrdinal :one
select coalesce(max(ordinal) + 1, 0)::int from type_fields where type_id = @type_id::uuid and space_id is null;

-- name: InsertTypeField :exec
insert into type_fields (tenant_id, id, type_id, field_id, required, required_from, visible_when, section, ordinal, editable_until)
values (app_tenant(), @id::uuid, @type_id::uuid, @field_id::uuid, @required::boolean, @required_from::text, @visible_when::text, @section::text, @ordinal::int, @editable_until::text);

-- name: UpdateTypeFieldWithOrdinal :exec
update type_fields set required = @required::boolean, required_from = @required_from::text, visible_when = @visible_when::text,
    section = @section::text, ordinal = @ordinal::int, editable_until = @editable_until::text where id = @id::uuid;

-- name: UpdateTypeFieldRules :exec
update type_fields set required = @required::boolean, required_from = @required_from::text, visible_when = @visible_when::text,
    section = @section::text, editable_until = @editable_until::text where id = @id::uuid;

-- name: DissociateTypeField :execrows
delete from type_fields tf using element_types t
where t.tenant_id = tf.tenant_id and t.id = tf.type_id and t.key = @type_key::text and tf.field_id = @field_id::uuid and tf.space_id is null;

-- name: ReorderTypeField :execrows
update type_fields tf set ordinal = @ordinal::int from field_defs f
where f.tenant_id = tf.tenant_id and f.id = tf.field_id and tf.type_id = @type_id::uuid and f.key = @key::text and tf.space_id is null;
