-- name: SearchEvents :many
select seq::bigint as seq, at::timestamptz as at, actor_account_id, actor_member_id, action::text as action,
	entity_type::text as entity_type, entity_id, payload
from audit_search(sqlc.narg(before)::bigint, sqlc.arg(page_limit)::int, sqlc.narg(action)::text, sqlc.narg(entity_type)::text,
	sqlc.narg(entity)::uuid, sqlc.narg(actor)::uuid, sqlc.narg(from_at)::timestamptz, sqlc.narg(to_at)::timestamptz);

-- name: SearchAreaEvents :many
select seq::bigint as seq, at::timestamptz as at, actor_account_id, actor_member_id, action::text as action,
	entity_type::text as entity_type, entity_id, payload
from audit_search_area(sqlc.narg(before)::bigint, sqlc.arg(page_limit)::int, sqlc.narg(action)::text, sqlc.narg(entity_type)::text,
	sqlc.narg(entity)::uuid, sqlc.narg(actor)::uuid, sqlc.narg(from_at)::timestamptz, sqlc.narg(to_at)::timestamptz,
	sqlc.narg(prefixes)::text[], sqlc.narg(entities)::uuid[], sqlc.narg(object_key)::text);
