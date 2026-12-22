-- name: RoleNames :many
select key, name from roles where 'object' = any(scopes) and key = any(sqlc.arg(keys)::text[]);

-- name: BodyNames :many
select id::text as k, name as n from governance_bodies where id::text = any(sqlc.arg(keys)::text[])
union all
select kind, string_agg(name, ', ' order by name) from governance_bodies
where kind = any(sqlc.arg(keys)::text[]) and not archived group by kind;

-- name: MemberNames :many
select id::text, display_name from members where id::text = any(sqlc.arg(keys)::text[]);

-- name: GroupNames :many
select id::text, name from groups where id::text = any(sqlc.arg(keys)::text[]);

-- name: ObjectRoleChoices :many
select key, name from roles where 'object' = any(scopes) order by lower(name);

-- name: BodyChoices :many
select id::text, name from governance_bodies where not archived order by lower(name), id;

-- name: GroupChoices :many
select id::text, name from groups order by lower(name), id;

-- name: ObjectRoleExists :one
select exists (select 1 from roles where 'object' = any(scopes) and key = $1);

-- name: GroupExists :one
select exists (select 1 from groups where id = sqlc.arg(id)::uuid);

-- name: ActiveMemberExists :one
select exists (select 1 from members where id::text = sqlc.arg(id)::text and status = 'active');
