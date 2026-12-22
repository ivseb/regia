-- name: ChangeAuthByNumber :one
select scope_review, scope_revision, id, number, element_id, request_element_id, authorized_at, authorized_by,
  coalesce(authorized_via, '') as authorized_via, coalesce(authorization_ref, '') as authorization_ref
from changes
where kind = 'change' and (number = sqlc.arg(number)::text or sqlc.arg(number)::text = any(aliases)) order by number = sqlc.arg(number)::text desc limit 1;

-- name: ChangeAuthByElement :one
select scope_review, scope_revision, id, number, element_id, request_element_id, authorized_at, authorized_by,
  coalesce(authorized_via, '') as authorized_via, coalesce(authorization_ref, '') as authorization_ref
from changes where element_id = $1;

-- name: SetChangeAuthorized :execrows
update changes set authorized_at = now(), authorized_by = sqlc.narg(authorized_by), authorized_via = sqlc.arg(via)::text,
  authorization_ref = nullif(sqlc.arg(ref)::text, ''), updated_at = now()
where id = sqlc.arg(id) and (authorized_at is null or authorized_via is distinct from sqlc.arg(via)::text or coalesce(authorization_ref, '') <> sqlc.arg(ref)::text);

-- name: ClearChangeAuthorized :execrows
update changes set authorized_at = null, authorized_by = null, authorized_via = null,
  authorization_ref = null, updated_at = now() where id = $1 and authorized_at is not null;
