-- name: TenantSecurity :one
select mfa_policy, updated_at from tenant_security;

-- name: CountPendingMFA :one
select count(*) from members m join accounts a on a.id = m.account_id
where m.status = 'active' and a.password_hash is not null and a.mfa_enabled_at is null
  and (sqlc.arg(policy)::text = 'all' or (sqlc.arg(policy)::text = 'admins' and exists (
	select 1 from role_assignments ra
	join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
	where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and r.permissions && array['*', 'tenant.admin']
	  and assignment_active(ra.valid_from, ra.expires_at)
	  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id))));

-- name: TenantSecurityForUpdate :one
select mfa_policy from tenant_security for update;

-- name: UpsertTenantSecurity :exec
insert into tenant_security (tenant_id, mfa_policy, updated_at, updated_by) values (app_tenant(), sqlc.arg(policy), now(), sqlc.narg(updated_by))
on conflict (tenant_id) do update set mfa_policy = excluded.mfa_policy, updated_at = now(), updated_by = excluded.updated_by;

-- name: CloseUnprotectedSessions :execrows
delete from sessions s using members m
where m.account_id = s.account_id and m.status = 'active'
  and s.auth_method = 'password' and not s.mfa and s.id is distinct from sqlc.narg(keep_session)::uuid
  and (sqlc.arg(policy)::text = 'all' or exists (
	select 1 from role_assignments ra
	join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
	where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and r.permissions && array['*', 'tenant.admin']
	  and assignment_active(ra.valid_from, ra.expires_at)
	  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id)));
