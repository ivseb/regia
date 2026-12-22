-- name: AccountIDByEmail :one
select id from accounts where lower(email) = sqlc.arg(email);

-- name: InsertAccountWithPassword :exec
insert into accounts (id, email, password_hash, display_name) values (sqlc.arg(id), sqlc.arg(email), sqlc.arg(password_hash)::text, sqlc.arg(display_name));

-- name: MarkPlatformAdmin :exec
update accounts set is_platform_admin = true where id = sqlc.arg(id);

-- name: SetPlatformAdmin :execrows
update accounts set is_platform_admin = sqlc.arg(is_admin) where lower(email) = sqlc.arg(email);

-- name: AccountPlatformInfo :one
select is_platform_admin, email, display_name from accounts where id = sqlc.arg(id);

-- name: MemberOfAccount :one
select id, status, member_type, coalesce(access_until <= now(), false)::bool as expired from members where account_id = sqlc.arg(account_id)::uuid;

-- name: ReactivateMember :exec
update members set status = 'active', suspended_source = null, member_type = 'standard',
	access_until = case when access_until <= now() then null else access_until end, updated_at = now()
where id = sqlc.arg(id);

-- name: HasActiveAdminAssignment :one
select exists (select 1 from role_assignments where member_id = sqlc.arg(member_id)::uuid and role_id = sqlc.arg(role_id)
	and space_id is null and element_id is null and unit_id is null and discovery_id is null and config_kind is null and (expires_at is null or expires_at > now()))::bool as has_role;

-- name: AccountAppearance :one
select coalesce(preferences->'appearance', '{}'::jsonb)::jsonb as appearance from accounts where id = sqlc.arg(id);

-- name: SetAccountAppearance :exec
update accounts set preferences = jsonb_set(preferences, '{appearance}', sqlc.arg(stored)::jsonb), updated_at = now() where id = sqlc.arg(id);
