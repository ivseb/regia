-- name: UpdateOAuthGrant :one
update oauth_grants set read_only = sqlc.arg(read_only), resource = sqlc.arg(resource)
where member_id = sqlc.arg(member_id) and client_id = sqlc.arg(client_id) and revoked_at is null and expires_at > now() returning id;

-- name: ExpireOAuthGrants :exec
update oauth_grants set revoked_at = now(), revoked_reason = 'expired'
where member_id = sqlc.arg(member_id) and client_id = sqlc.arg(client_id) and revoked_at is null;

-- name: CountLiveOAuthGrants :one
select count(*) from oauth_grants where member_id = sqlc.arg(member_id) and revoked_at is null and expires_at > now();

-- name: InsertOAuthGrant :one
insert into oauth_grants (tenant_id, member_id, client_id, read_only, resource, expires_at)
values (sqlc.arg(tenant_id), sqlc.arg(member_id), sqlc.arg(client_id), sqlc.arg(read_only), sqlc.arg(resource), sqlc.arg(expires_at)) returning id;

-- name: InsertOAuthCode :exec
insert into oauth_tokens (tenant_id, grant_id, kind, token_hash, redirect_uri, code_challenge, expires_at)
values (sqlc.arg(tenant_id), sqlc.arg(grant_id), 'code', sqlc.arg(token_hash), sqlc.arg(redirect_uri)::text, sqlc.arg(code_challenge)::text, sqlc.arg(expires_at));

-- name: LoadOAuthGrant :one
select g.id, g.member_id, g.client_id, g.resource, g.read_only,
	(g.revoked_at is null and g.expires_at > now() and c.revoked_at is null
	and m.status = 'active' and m.account_id is not null and (m.access_until is null or m.access_until > now())
	and t.status = 'active' and (select enabled from oauth_settings)
	and coalesce((select enabled from mcp_oauth_settings where tenant_id = app_tenant()), true))::bool as usable
from oauth_grants g
join oauth_clients c on c.id = g.client_id
join members m on m.tenant_id = g.tenant_id and m.id = g.member_id
join tenants t on t.id = g.tenant_id
where g.id = sqlc.arg(id);

-- name: InsertOAuthAccessRefresh :exec
insert into oauth_tokens (tenant_id, grant_id, kind, token_hash, expires_at)
values (sqlc.arg(tenant_id), sqlc.arg(grant_id), 'access', sqlc.arg(access_hash), sqlc.arg(access_expires)),
	(sqlc.arg(tenant_id), sqlc.arg(grant_id), 'refresh', sqlc.arg(refresh_hash), sqlc.arg(refresh_expires));

-- name: TouchOAuthGrant :exec
update oauth_grants set last_used_at = now() where id = sqlc.arg(id);

-- name: TouchOAuthGrantMinutely :exec
update oauth_grants set last_used_at = now() where id = sqlc.arg(id) and (last_used_at is null or last_used_at < now() - interval '1 minute');

-- name: RevokeOAuthGrantRow :execrows
update oauth_grants set revoked_at = now(), revoked_reason = sqlc.arg(reason)::text where id = sqlc.arg(id) and revoked_at is null;

-- name: DeleteGrantTokens :exec
delete from oauth_tokens where grant_id = sqlc.arg(grant_id);

-- name: OAuthTokenTenant :one
-- La funzione dà NULL se il token non esiste: il case tiene il risultato nullabile.
select case when true then oauth_token_tenant(sqlc.arg(hash))::text end as tenant_id;

-- name: LockOAuthCode :one
select grant_id, redirect_uri::text as redirect_uri, code_challenge::text as code_challenge, expires_at, used_at from oauth_tokens
where token_hash = sqlc.arg(token_hash) and kind = 'code' for update;

-- name: LockOAuthRefresh :one
select grant_id, expires_at, used_at from oauth_tokens where token_hash = sqlc.arg(token_hash) and kind = 'refresh' for update;

-- name: MarkOAuthTokenUsed :exec
update oauth_tokens set used_at = now() where token_hash = sqlc.arg(token_hash);

-- name: OAuthTokenOwner :one
select t.grant_id, t.kind, g.client_id, g.member_id from oauth_tokens t
join oauth_grants g on g.tenant_id = t.tenant_id and g.id = t.grant_id where t.token_hash = sqlc.arg(token_hash);

-- name: DeleteOAuthToken :exec
delete from oauth_tokens where token_hash = sqlc.arg(token_hash);

-- name: ResolveOAuthAccess :one
select g.id, g.client_id, g.resource, g.read_only, g.member_id, m.account_id::uuid as account_id, m.member_type, t.slug, t.name,
	(g.revoked_at is null and g.expires_at > now() and c.revoked_at is null
	and m.status = 'active' and m.account_id is not null and (m.access_until is null or m.access_until > now())
	and t.status = 'active' and (select enabled from oauth_settings)
	and coalesce((select enabled from mcp_oauth_settings where tenant_id = app_tenant()), true))::bool as usable
from oauth_tokens tk
join oauth_grants g on g.tenant_id = tk.tenant_id and g.id = tk.grant_id
join oauth_clients c on c.id = g.client_id
join members m on m.tenant_id = g.tenant_id and m.id = g.member_id
join tenants t on t.id = g.tenant_id
where tk.token_hash = sqlc.arg(token_hash) and tk.kind = 'access' and tk.expires_at > now();

-- name: ListOAuthGrants :many
select g.id, g.client_id, c.name as client_name, c.redirect_uris, g.read_only, g.member_id, coalesce(m.display_name, '')::text as member_name,
	g.created_at, g.expires_at, g.last_used_at, (c.revoked_at is not null)::bool as client_revoked
from oauth_grants g
join oauth_clients c on c.id = g.client_id
join members m on m.tenant_id = g.tenant_id and m.id = g.member_id
where g.revoked_at is null and g.expires_at > now() and (sqlc.narg(member_id)::uuid is null or g.member_id = sqlc.narg(member_id))
order by coalesce(g.last_used_at, g.created_at) desc limit 500;

-- name: LockOAuthGrantOwner :one
select member_id, client_id from oauth_grants where id = sqlc.arg(id) and revoked_at is null for update;
