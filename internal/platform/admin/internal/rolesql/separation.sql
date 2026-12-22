-- name: RoleIncompatiblePairs :many
select role_a::text as role_a, role_b::text as role_b from role_incompatibilities order by 1, 2;

-- name: CountRolesByID :one
select count(*) from roles where id = sqlc.arg(role_id)::uuid or id = any(sqlc.arg(others)::uuid[]);
