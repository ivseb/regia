-- name: MFAGate :one
select (mfa_enabled_at is not null and mfa_secret_enc is not null)::bool as enabled, account_mfa_required(sqlc.arg(id)) as required
from accounts where id = sqlc.arg(id);

-- name: DeleteChallengesOfAccount :exec
delete from mfa_challenges where account_id = sqlc.arg(account_id) or expires_at < now();

-- name: InsertChallenge :exec
insert into mfa_challenges (token_hash, account_id, purpose, ip, user_agent, expires_at)
values (sqlc.arg(token_hash), sqlc.arg(account_id), sqlc.arg(purpose), sqlc.narg(ip)::inet, sqlc.arg(user_agent)::text, sqlc.arg(expires_at));

-- name: CountChallengeAttempt :one
update mfa_challenges set attempts = attempts + 1
where token_hash = sqlc.arg(token_hash) and purpose = sqlc.arg(purpose) and expires_at > now() and attempts < sqlc.arg(max_attempts)
returning account_id;

-- name: DeleteChallenge :execrows
delete from mfa_challenges where token_hash = sqlc.arg(token_hash);

-- name: SetupChallengeAccount :one
select account_id from mfa_challenges where token_hash = sqlc.arg(token_hash) and purpose = 'setup' and expires_at > now();

-- name: LockActiveMFASecret :one
select mfa_secret_enc, mfa_last_step from accounts where id = sqlc.arg(id) and mfa_enabled_at is not null for update;

-- name: SetMFALastStep :exec
update accounts set mfa_last_step = sqlc.arg(step)::bigint where id = sqlc.arg(id);

-- name: UseRecoveryCode :execrows
update mfa_recovery_codes set used_at = now() where account_id = sqlc.arg(account_id) and code_hash = sqlc.arg(code_hash) and used_at is null;

-- name: MFAStatus :one
select (password_hash is not null)::bool as available, (mfa_enabled_at is not null and mfa_secret_enc is not null)::bool as enabled, mfa_enabled_at as enabled_at,
	(select count(*) from mfa_recovery_codes where account_id = a.id and used_at is null) as recovery_left, account_mfa_required(a.id) as required
from accounts a where a.id = sqlc.arg(id);

-- name: AccountForMFASetup :one
select email, (password_hash is not null)::bool as has_password, (mfa_enabled_at is not null)::bool as enabled from accounts where id = sqlc.arg(id);

-- name: SetPendingMFA :exec
update accounts set mfa_pending_enc = sqlc.arg(sealed) where id = sqlc.arg(id);

-- name: LockPendingMFA :one
select mfa_pending_enc, (mfa_enabled_at is not null)::bool as enabled from accounts where id = sqlc.arg(id) for update;

-- name: ActivatePendingMFA :exec
update accounts set mfa_secret_enc = mfa_pending_enc, mfa_pending_enc = null,
	mfa_enabled_at = now(), mfa_last_step = sqlc.arg(step)::bigint where id = sqlc.arg(id);

-- name: SetSessionMFA :exec
update sessions set mfa = true where id = sqlc.arg(id);

-- name: AccountMFARequired :one
select account_mfa_required(sqlc.arg(account_id));

-- name: ResetAccountMFA :exec
update accounts set mfa_secret_enc = null, mfa_pending_enc = null, mfa_enabled_at = null,
	mfa_last_step = null where id = sqlc.arg(id);

-- name: DeleteAccountChallenges :exec
delete from mfa_challenges where account_id = sqlc.arg(account_id);

-- name: DeleteRecoveryCodes :exec
delete from mfa_recovery_codes where account_id = sqlc.arg(account_id);

-- name: InsertRecoveryCode :execrows
insert into mfa_recovery_codes (account_id, code_hash) values (sqlc.arg(account_id), sqlc.arg(code_hash)) on conflict do nothing;
