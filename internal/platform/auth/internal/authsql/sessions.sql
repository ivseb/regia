-- name: AccountByEmail :one
select id, password_hash, is_platform_admin from accounts where lower(email) = sqlc.arg(email);

-- name: InitialTenant :one
select m.tenant_id::uuid as tenant_id, (bool_or(m.member_type = 'supplier') over ())::bool as supplier from account_memberships(sqlc.arg(account_id)) m
left join accounts a on a.id = sqlc.arg(account_id) and a.last_tenant_id = m.tenant_id
where m.status = 'active'
order by (a.id is null), m.name limit 1;

-- name: InsertSession :exec
insert into sessions (id, account_id, token_hash, active_tenant_id, ip, user_agent, expires_at, auth_method, mfa)
values (sqlc.arg(id), sqlc.arg(account_id), sqlc.arg(token_hash), sqlc.narg(active_tenant_id)::uuid, sqlc.narg(ip)::inet,
	sqlc.arg(user_agent)::text, sqlc.arg(expires_at), sqlc.arg(auth_method), sqlc.arg(mfa));

-- name: TouchAccountLogin :exec
update accounts set last_login_at = now() where id = sqlc.arg(id);

-- name: SessionByTokenHash :one
select s.id, a.id as account_id, a.email, a.display_name, a.is_platform_admin, s.active_tenant_id, s.auth_method, s.mfa,
	s.impersonated_account_id, s.impersonation_read_only
from sessions s join accounts a on a.id = s.account_id
where s.token_hash = sqlc.arg(token_hash) and s.expires_at > now();

-- name: ResetSessionTenant :exec
update sessions set active_tenant_id = sqlc.narg(tenant_id)::uuid, impersonated_account_id = null, impersonation_read_only = false
where id = sqlc.arg(session_id);

-- name: SetSessionTenant :exec
update sessions set active_tenant_id = sqlc.arg(tenant_id)::uuid where id = sqlc.arg(session_id);

-- name: SetAccountLastTenant :exec
update accounts set last_tenant_id = sqlc.arg(tenant_id)::uuid where id = sqlc.arg(account_id);

-- name: DeleteSession :exec
delete from sessions where id = sqlc.arg(id);

-- name: DeleteExpiredSessions :execrows
delete from sessions where expires_at < now();

-- name: DeleteExpiredMFAChallenges :exec
delete from mfa_challenges where expires_at < now();

-- name: DeleteOldPasswordResets :exec
delete from password_resets where expires_at < now() - interval '30 days';

-- name: PurgeOAuthData :one
select oauth_purge();

-- name: AccountMemberships :many
select tenant_id::uuid as tenant_id, slug::text as slug, name::text as name, member_id::uuid as member_id, member_type::text as member_type, status::text as status from account_memberships(sqlc.arg(account_id));

-- name: AccountEmailName :one
select email, display_name from accounts where id = sqlc.arg(id);

-- name: ClearSessionImpersonation :exec
update sessions set impersonated_account_id = null, impersonation_read_only = false where id = sqlc.arg(id);

-- name: SetSessionImpersonation :exec
update sessions set impersonated_account_id = sqlc.arg(account_id), impersonation_read_only = sqlc.arg(read_only) where id = sqlc.arg(session_id);

-- name: ImpersonableAccount :one
select account_id from members
where id = sqlc.arg(member_id) and status = 'active' and (access_until is null or access_until > now());
