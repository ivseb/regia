-- name: SetDue :exec
update elements set due_at = sqlc.narg(due_at), version = version + 1, updated_by = sqlc.narg(updated_by) where id = sqlc.arg(id);

-- name: LabelUses :many
select t.id, t.name, coalesce(t.color, '')::text as color,
	(select count(*) from element_tags et join elements e on e.tenant_id = et.tenant_id and e.id = et.element_id and e.deleted_at is null
	  where et.tag_id = t.id)::int as uses
from tags t where t.owner_id is null order by lower(t.name);

-- name: SharedTagName :one
select name from tags where id::text = sqlc.arg(id)::text and owner_id is null;

-- name: SharedTagNameTaken :one
select exists (select 1 from tags where owner_id is null and lower(name) = lower(sqlc.arg(name)::text) and id::text <> sqlc.arg(id)::text);

-- name: RenameTag :exec
update tags set name = sqlc.arg(name)::text where id::text = sqlc.arg(id)::text;

-- name: DeleteElementTags :execrows
delete from element_tags where tag_id::text = sqlc.arg(tag_id)::text;

-- name: DeleteSharedTag :exec
delete from tags where id::text = sqlc.arg(id)::text and owner_id is null;

-- name: DeletionFacts :one
select (select count(*) from elements where parent_id = sqlc.arg(element_id)::uuid and deleted_at is null)::int as children,
	coalesce((select sum(minutes) from work_logs where element_id = sqlc.arg(element_id)::uuid), 0)::int as minutes,
	(select count(*) from relations where (source_id = sqlc.arg(element_id)::uuid or target_id = sqlc.arg(element_id)::uuid) and type_id <> (select id from relation_types where key = 'planned_in'))::int as links;

-- name: Descendants :many
with recursive t as (
		select id, 0 as d from elements where id = sqlc.arg(id)::uuid
		union all
		select c.id, t.d + 1 from elements c join t on c.parent_id = t.id where c.deleted_at is null and t.d < 10)
select e.id from t join elements e on e.id = t.id order by t.d, e.number;

-- name: TypesMissingIn :many
select distinct t.name from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
where e.id::text = any(sqlc.arg(ids)::text[]) and not exists (select 1 from space_types st where st.space_id = sqlc.arg(space_id) and st.type_id = e.type_id)
order by t.name;

-- name: DetachParent :exec
update elements set parent_id = null where id = sqlc.arg(id);

-- name: TypeHasPrefix :one
select (ref_prefix is not null)::boolean from element_types where id = sqlc.arg(id);

-- name: ReserveNumbers :one
update spaces set next_number = next_number + sqlc.arg(plain)::bigint, next_aux_number = next_aux_number + sqlc.arg(aux)::bigint where id = sqlc.arg(id)
returning (next_number - sqlc.arg(plain)::bigint)::bigint as next_plain, (next_aux_number - sqlc.arg(aux)::bigint)::bigint as next_aux;

-- name: MoveElementToSpace :exec
update elements set space_id = sqlc.arg(space_id), number = sqlc.arg(number)::bigint, rank = null, version = version + 1, updated_by = sqlc.narg(updated_by) where id = sqlc.arg(id);

-- name: ChildTypeKeys :many
select distinct t.key from elements c join element_types t on t.tenant_id = c.tenant_id and t.id = c.type_id
where c.parent_id = sqlc.arg(parent_id)::uuid and c.deleted_at is null;

-- name: TypeByKey :one
select id, name, (archived_at is not null)::boolean as archived from element_types where key = sqlc.arg(key)::text;

-- name: SpaceAdmitsType :one
select exists (select 1 from space_types where space_id = sqlc.arg(space_id) and type_id = sqlc.arg(type_id)::uuid);

-- name: TypePrefixesDiffer :one
select ((select coalesce(ref_prefix, '') from element_types where key = sqlc.arg(first_key)::text) <> (select coalesce(ref_prefix, '') from element_types where key = sqlc.arg(second_key)::text))::boolean;

-- name: SetElementType :exec
update elements set type_id = sqlc.arg(type_id)::uuid, version = version + 1, updated_by = sqlc.narg(updated_by) where id = sqlc.arg(id);
