-- name: IsDescendantOf :one
with recursive up(id, depth) as (
	select parent_id, 0 from elements where id = sqlc.arg(parent_id)::uuid
	union all
	select e.parent_id, up.depth + 1 from elements e join up on e.id = up.id where up.depth < 50
)
select exists (select 1 from up where id = sqlc.arg(page_id)::uuid)::bool as present;


-- name: SetPageParent :exec
update elements set parent_id = sqlc.narg(parent_id)::uuid, rank = sqlc.arg(rank)::text where id = sqlc.arg(id)::uuid;


-- name: SpaceAcceptsType :one
select exists (select 1 from space_types st join element_types t on t.tenant_id = st.tenant_id and t.id = st.type_id
	where st.space_id = sqlc.arg(space_id)::uuid and t.key = sqlc.arg(type_key)::text)::bool as present;


-- name: PageSubtree :many
with recursive t(id, depth) as (
	select id, 0 from elements where id = sqlc.arg(id)::uuid
	union all
	select e.id, t.depth + 1 from elements e join t on e.parent_id = t.id where e.deleted_at is null and t.depth < 60)
select e.id::text as id, ty.key as kind, coalesce(k.controlled, false)::bool as controlled, coalesce(o.category, '')::text as category,
	(e.confidential_root_id is not null)::bool as secret
from t join elements e on e.id = t.id
join element_types ty on ty.tenant_id = e.tenant_id and ty.id = e.type_id
left join kb_pages k on k.tenant_id = e.tenant_id and k.element_id = e.id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
order by t.depth, e.rank collate "C" nulls last, e.number;


-- name: NextSpaceNumber :one
update spaces set next_number = next_number + 1 where id = sqlc.arg(id)::uuid returning (next_number - 1)::bigint as number;


-- name: MoveRootToSpace :exec
update elements set space_id = sqlc.arg(space_id)::uuid, number = sqlc.arg(number)::bigint, parent_id = sqlc.narg(parent_id)::uuid, rank = sqlc.arg(rank)::text
where id = sqlc.arg(id)::uuid;


-- name: MoveDescendantToSpace :exec
update elements set space_id = sqlc.arg(space_id)::uuid, number = sqlc.arg(number)::bigint where id = sqlc.arg(id)::uuid;


-- name: ReparentChildren :exec
update elements set parent_id = sqlc.narg(new_parent_id)::uuid where parent_id = sqlc.arg(parent_id)::uuid and deleted_at is null;


-- name: SoftDeletePage :exec
update elements set deleted_at = now(), updated_by = sqlc.narg(updated_by)::uuid where id = sqlc.arg(id)::uuid;


-- name: DeletePageLocks :exec
delete from page_locks where element_id = sqlc.arg(page_id)::uuid;

