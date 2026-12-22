-- name: WorkItemTypes :many
select key from element_types
where module = 'work' and archived_at is null and key <> sqlc.arg(sprint)::text and (sqlc.arg(with_epic)::bool or key <> sqlc.arg(epic)::text)
order by coalesce(array_position(sqlc.arg(system_order)::text[], key), 99), lower(name), key;

-- name: TypeArchived :one
select coalesce(archived_at is not null, false)::bool from element_types where key = $1;

-- name: TypeModule :one
select module from element_types where id = $1;

-- name: CreateTypes :many
select t.key, t.name, coalesce(t.color, '') as color,
	exists (select 1 from type_fields tf join field_defs f on f.tenant_id = tf.tenant_id and f.id = tf.field_id
	         where tf.type_id = t.id and tf.space_id is null and f.key = sqlc.arg(points_field)::text and not f.archived) as points
from element_types t where t.key = any(sqlc.arg(keys)::text[]) and t.archived_at is null;

-- name: TypeIDs :many
select key, id::text as id from element_types where key = any(sqlc.arg(keys)::text[]);

-- name: RelationTypeID :one
select id from relation_types where key = $1;
