-- name: ClearSessions :exec
delete from sessions;

-- name: ClearTokens :exec
delete from api_tokens;

-- name: PasswordAccounts :many
select id from accounts where password_hash is not null;

-- name: SetPassword :exec
update accounts set password_hash = sqlc.arg(hash)::text where id = sqlc.arg(id);

-- name: HasUnexpectedSecrets :one
select (exists(select from accounts where mfa_secret_enc is not null)
    or exists(select from webhooks)
    or exists(select from ai_providers where secret_enc is not null)
    or exists(select from ai_settings where secret_enc is not null))::boolean as unexpected;

-- name: Credentials :many
select 'integration:'::text as prefix, tenant_id, id, secret_enc as sealed
from integrations where secret_enc is not null
union all
select 'ops-action:'::text, tenant_id, id, trigger_secret_enc
from ops_actions where trigger_secret_enc is not null;

-- name: SetIntegrationSecret :exec
update integrations set secret_enc = sqlc.arg(sealed) where tenant_id = sqlc.arg(tenant_id) and id = sqlc.arg(id);

-- name: SetActionSecret :exec
update ops_actions set trigger_secret_enc = sqlc.arg(sealed) where tenant_id = sqlc.arg(tenant_id) and id = sqlc.arg(id);
