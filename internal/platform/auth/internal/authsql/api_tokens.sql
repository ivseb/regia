-- name: CountAPITokens :one
select count(*) from api_tokens where member_id = sqlc.arg(member_id);

-- name: InsertAPIToken :exec
insert into api_tokens (tenant_id, id, member_id, name, token_hash, scopes, expires_at, hint, mfa_verified)
values (sqlc.arg(tenant_id), sqlc.arg(id), sqlc.arg(member_id), sqlc.arg(name), sqlc.arg(token_hash), sqlc.arg(scopes), sqlc.arg(expires_at), sqlc.arg(hint), sqlc.arg(mfa_verified));

-- name: ListAPITokens :many
select id, name, hint, scopes, expires_at, last_used_at, created_at
from api_tokens where member_id = sqlc.arg(member_id) order by created_at desc;

-- name: DeleteAPIToken :execrows
delete from api_tokens where id = sqlc.arg(id) and member_id = sqlc.arg(member_id);

-- name: APITokenGrant :one
select tenant_id::uuid as tenant_id, token_id::uuid as token_id, member_id::uuid as member_id, account_id::uuid as account_id, member_type::text as member_type, slug::text as slug, name::text as name, scopes from api_token_use(sqlc.arg(hash));

-- name: PipelineKeyGrant :one
select tenant_id::uuid as tenant_id, key_id::uuid as key_id, application_id::uuid as application_id, member_id::uuid as member_id, account_id::uuid as account_id, member_type::text as member_type, slug::text as slug, name::text as name from pipeline_key_use(sqlc.arg(hash));
