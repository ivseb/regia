-- name: CountActiveSCIMTokens :one
select count(*) from scim_tokens where revoked_at is null;

-- name: InsertSCIMToken :exec
insert into scim_tokens (tenant_id, id, name, token_hash, hint, created_by) values (app_tenant(), sqlc.arg(id), sqlc.arg(name), sqlc.arg(token_hash), sqlc.arg(hint), sqlc.narg(created_by));

-- name: RevokeSCIMToken :execrows
update scim_tokens set revoked_at = now() where id = sqlc.arg(id) and revoked_at is null;

-- name: SCIMTokenUse :one
select tenant_id::uuid as tenant_id, token_id::uuid as token_id from scim_token_use(sqlc.arg(token_hash)::bytea);

-- name: ProvisioningTargets :many
select tenant_id::uuid as tenant_id, allowed_domains, groups_claim::text as groups_claim, groups_separator::text as groups_separator, mapped_keys from idp_provisioning_targets();

-- name: ActiveAccountMemberships :many
select tenant_id::uuid as tenant_id, member_id::uuid as member_id from account_memberships(sqlc.arg(account_id)::uuid) where status = 'active';

-- name: AccountHasMember :one
select exists (select 1 from members where account_id = sqlc.arg(account_id)::uuid);

-- name: InsertProvisionedMember :exec
insert into members (tenant_id, id, account_id, display_name, email, member_type, status, origin)
values (app_tenant(), sqlc.arg(id), sqlc.arg(account_id)::uuid, sqlc.arg(display_name), sqlc.arg(email)::text, 'standard', 'active', 'oidc') on conflict do nothing;

-- name: JoinAllMembersGroup :exec
insert into group_members (tenant_id, group_id, member_id)
select app_tenant(), id, sqlc.arg(member_id)::uuid from groups where system_kind = 'all_members' on conflict do nothing;

-- name: SetMemberDepartment :exec
update members set idp_department = nullif(sqlc.arg(department)::text, '') where id = sqlc.arg(id) and idp_department is distinct from nullif(sqlc.arg(department)::text, '');

-- name: InsertSeenIdPGroups :exec
insert into idp_groups (tenant_id, external_id, display_name, source)
select distinct on (lower(v)) app_tenant(), v, v, 'oidc' from unnest(sqlc.arg(names)::text[]) v
on conflict (tenant_id, lower(external_id)) do update set source = 'oidc', updated_at = now() where idp_groups.source = 'manual';

-- name: DeleteStaleIdPMemberships :execrows
delete from idp_group_members m using idp_groups g
where m.member_id = sqlc.arg(member_id) and g.tenant_id = m.tenant_id and g.id = m.idp_group_id and not (lower(g.external_id) = any(sqlc.arg(keep)::text[]));

-- name: InsertIdPMemberships :execrows
insert into idp_group_members (tenant_id, idp_group_id, member_id)
select app_tenant(), g.id, sqlc.arg(member_id)::uuid from idp_groups g where lower(g.external_id) = any(sqlc.arg(keep)::text[])
on conflict do nothing;
