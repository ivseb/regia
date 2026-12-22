-- name: IdentityAccount :one
select account_id from account_identities where issuer = sqlc.arg(issuer) and subject = sqlc.arg(subject);

-- name: TouchIdentity :exec
update account_identities set last_login_at = now() where issuer = sqlc.arg(issuer) and subject = sqlc.arg(subject);

-- name: AccountIDByEmail :one
select id from accounts where lower(email) = sqlc.arg(email);

-- name: InsertAccount :one
insert into accounts (email, display_name) values (sqlc.arg(email), sqlc.arg(display_name)) returning id;

-- name: IssuerLinked :one
select exists (select 1 from account_identities where account_id = sqlc.arg(account_id) and issuer = sqlc.arg(issuer));

-- name: InsertIdentity :one
insert into account_identities (account_id, issuer, subject, last_login_at)
values (sqlc.arg(account_id), sqlc.arg(issuer), sqlc.arg(subject), now()) returning id;

-- name: AccountLoginInfo :one
select (password_hash is not null)::bool as has_password, last_login_at from accounts where id = sqlc.arg(id);

-- name: LinkedIdentities :many
select issuer, created_at as linked_at, last_login_at from account_identities where account_id = sqlc.arg(account_id) order by created_at;
