-- name: OAuthSettings :one
select enabled, registration_enabled, updated_at from oauth_settings;

-- name: UpdateOAuthSettings :one
update oauth_settings set enabled = sqlc.arg(enabled), registration_enabled = sqlc.arg(registration_enabled), updated_at = now(), updated_by = sqlc.arg(account_id)::uuid
returning enabled, registration_enabled, updated_at;

-- name: CountActiveOAuthClients :one
select count(*) from oauth_clients where revoked_at is null;

-- name: InsertOAuthClient :one
insert into oauth_clients (name, client_uri, software_id, software_version, redirect_uris, created_ip)
values (sqlc.arg(name), nullif(sqlc.arg(client_uri)::text, ''), nullif(sqlc.arg(software_id)::text, ''), nullif(sqlc.arg(software_version)::text, ''),
	sqlc.arg(redirect_uris), sqlc.narg(created_ip)::inet) returning id, created_at;

-- name: OAuthClientByID :one
select id, name, coalesce(client_uri, '')::text as client_uri, coalesce(software_id, '')::text as software_id, coalesce(software_version, '')::text as software_version,
	redirect_uris, created_at, last_used_at, revoked_at
from oauth_clients where id = sqlc.arg(id);

-- name: ActiveOAuthClientByID :one
select id, name, coalesce(client_uri, '')::text as client_uri, coalesce(software_id, '')::text as software_id, coalesce(software_version, '')::text as software_version,
	redirect_uris, created_at, last_used_at, revoked_at
from oauth_clients where id = sqlc.arg(id) and revoked_at is null;

-- name: ListOAuthClients :many
select c.id, c.name, coalesce(c.client_uri, '')::text as client_uri, coalesce(c.software_id, '')::text as software_id,
	coalesce(c.software_version, '')::text as software_version, c.redirect_uris, c.created_at, c.last_used_at, c.revoked_at,
	coalesce(u.grants, 0)::bigint as grants
from oauth_clients c left join oauth_client_usage() u on u.client_id = c.id order by c.created_at desc limit 500;

-- name: RevokeOAuthClient :execrows
update oauth_clients set revoked_at = now(), revoked_by = sqlc.arg(account_id)::uuid where id = sqlc.arg(id) and revoked_at is null;

-- name: DeleteClientRequests :exec
delete from oauth_requests where client_id = sqlc.arg(client_id);

-- name: InsertOAuthRequest :one
insert into oauth_requests (client_id, redirect_uri, state, code_challenge, scope, resource, created_ip, expires_at)
values (sqlc.arg(client_id), sqlc.arg(redirect_uri), nullif(sqlc.arg(state)::text, ''), sqlc.arg(code_challenge), sqlc.arg(scope), sqlc.arg(resource),
	sqlc.narg(created_ip)::inet, sqlc.arg(expires_at)) returning id;

-- name: BindOAuthRequest :one
update oauth_requests set account_id = sqlc.arg(account_id)::uuid
where id = sqlc.arg(id) and (account_id is null or account_id = sqlc.arg(account_id)) and expires_at > now()
returning id, client_id, redirect_uri, state, scope, resource, expires_at, code_challenge;

-- name: ConsumeOAuthRequest :execrows
delete from oauth_requests where id = sqlc.arg(id) and account_id = sqlc.arg(account_id)::uuid and expires_at > now();

-- name: TouchOAuthClient :exec
update oauth_clients set last_used_at = now() where id = sqlc.arg(id);

-- name: TouchOAuthClientHourly :exec
update oauth_clients set last_used_at = now() where id = sqlc.arg(id) and (last_used_at is null or last_used_at < now() - interval '1 hour');

-- name: TenantOAuthOpen :one
select coalesce((select mcp_enabled from ai_settings where tenant_id = app_tenant()), false)::bool as mcp_on,
	coalesce((select enabled from mcp_oauth_settings where tenant_id = app_tenant()), true)::bool as oauth_on;

-- name: UpsertTenantOAuth :exec
insert into mcp_oauth_settings (tenant_id, enabled) values (sqlc.arg(tenant_id), sqlc.arg(enabled))
on conflict (tenant_id) do update set enabled = excluded.enabled, updated_at = now();
