-- name: InsertInvitation :exec
insert into invitations (tenant_id, id, member_id, token_hash, new_account, created_by, expires_at)
values (app_tenant(), sqlc.arg(id), sqlc.arg(member_id), sqlc.arg(token_hash), sqlc.arg(new_account), sqlc.narg(created_by), sqlc.arg(expires_at));

-- name: ExpirePasswordResets :exec
update password_resets set used_at = now() where account_id = sqlc.arg(account_id) and used_at is null;

-- name: InsertPasswordReset :exec
insert into password_resets (id, account_id, token_hash, issued_tenant_id, issued_by, expires_at)
values (sqlc.arg(id), sqlc.arg(account_id), sqlc.arg(token_hash), app_tenant(), sqlc.narg(issued_by), sqlc.arg(expires_at));

-- name: MemberInvitationState :one
select m.status, coalesce(a.password_hash is null and not exists
	(select 1 from account_identities ai where ai.account_id = a.id), false)::bool as new_account
from members m left join accounts a on a.id = m.account_id where m.id = sqlc.arg(id);

-- name: InvitationTenant :one
select case when true then invitation_tenant(sqlc.arg(token_hash)::bytea)::text end;

-- name: InvitationInfo :one
select t.name, m.display_name, coalesce(nullif(m.email, ''), a.email) as email, i.expires_at,
		i.new_account, (a.password_hash is not null)::bool as has_password
from invitations i
join members m on m.tenant_id = i.tenant_id and m.id = i.member_id and m.status = 'invited'
join accounts a on a.id = m.account_id
join tenants t on t.id = i.tenant_id
where i.token_hash = sqlc.arg(token_hash) and i.accepted_at is null and i.revoked_at is null and i.expires_at > now();

-- name: InvitationForAccept :one
select i.id, i.member_id, a.id as account_id, i.new_account, (a.password_hash is not null)::bool as has_password
from invitations i
join members m on m.tenant_id = i.tenant_id and m.id = i.member_id and m.status = 'invited'
join accounts a on a.id = m.account_id
where i.token_hash = sqlc.arg(token_hash) and i.accepted_at is null and i.revoked_at is null and i.expires_at > now()
for update of i;

-- name: SetAccountDisplayName :exec
update accounts set display_name = sqlc.arg(display_name), updated_at = now() where id = sqlc.arg(id);

-- name: SetMemberDisplayName :exec
update members set display_name = sqlc.arg(display_name) where id = sqlc.arg(id);

-- name: SetAccountPasswordHash :exec
update accounts set password_hash = sqlc.arg(password_hash)::text, updated_at = now() where id = sqlc.arg(id);

-- name: ActivateMember :exec
update members set status = 'active', updated_at = now() where id = sqlc.arg(id);

-- name: AcceptInvitation :exec
update invitations set accepted_at = now() where id = sqlc.arg(id);

-- name: PasswordResetInfo :one
select a.email, r.expires_at from password_resets r join accounts a on a.id = r.account_id
where r.token_hash = sqlc.arg(token_hash) and r.used_at is null and r.expires_at > now();

-- name: UsePasswordReset :one
update password_resets set used_at = now()
where token_hash = sqlc.arg(token_hash) and used_at is null and expires_at > now() returning id, account_id;

-- name: DeleteMFAChallenges :exec
delete from mfa_challenges where account_id = sqlc.arg(account_id);
