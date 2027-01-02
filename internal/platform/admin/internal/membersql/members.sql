-- name: ListMembers :many
-- unit_id prende il reparto con tutto ciò che gli sta sotto; no_group chi non è in nessun gruppo, senza contare
-- i gruppi di sistema, che comprendono tutti. sort: name, unit o last_login; chi non ha il dato resta in fondo.
with recursive below(id) as (
  select u.id from org_units u where u.id = sqlc.narg(unit_id)::uuid
  union
  select c.id from org_units c join below b on c.parent_id = b.id where not c.archived
)
select m.id, m.display_name, coalesce(nullif(m.email, ''), a.email, '') as email, m.member_type, m.status,
       (m.account_id is not null)::bool as has_account, a.last_login_at, coalesce(a.password_hash is not null, false)::bool as has_password,
       exists (select 1 from account_identities ai where ai.account_id = m.account_id) as sso,
       coalesce(a.mfa_enabled_at is not null and a.mfa_secret_enc is not null, false)::bool as mfa,
       coalesce((select jsonb_agg(jsonb_build_object('id', r.id, 'name', r.name, 'key', r.key,
                   'assignment_id', ra.id, 'via_group', g.name,
                   'admin', r.permissions && array['*', 'tenant.admin'], 'expires_at', ra.expires_at) order by r.name, g.name)
                 from role_assignments ra
                 join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
                 left join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
                 where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
                   and assignment_active(ra.valid_from, ra.expires_at)
                   and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id)), '[]') as roles,
       coalesce((select jsonb_agg(jsonb_build_object('id', g.id, 'name', g.name, 'system', g.system_kind is not null, 'expires_at', gm.expires_at) order by g.system_kind nulls first, lower(g.name))
                 from group_members gm join groups g on g.tenant_id = gm.tenant_id and g.id = gm.group_id where gm.member_id = m.id), '[]') as groups,
       coalesce((select jsonb_agg(jsonb_build_object('id', u.id, 'name', u.name, 'kind', u.kind, 'primary', um.is_primary)
                   order by um.is_primary desc, lower(u.name))
                 from unit_members um join org_units u on u.tenant_id = um.tenant_id and u.id = um.unit_id
                 where um.member_id = m.id and not u.archived and (um.valid_to is null or um.valid_to >= current_date)), '[]') as units,
       case when true then (select max(i.expires_at) from invitations i where i.member_id = m.id and i.accepted_at is null and i.revoked_at is null and i.expires_at > now()) end as invite_expires_at,
       m.created_at, m.origin, m.suspended_source, m.access_until
from members m left join accounts a on a.id = m.account_id
-- Il reparto che la pagina scrive per primo: la società conta solo per chi non ne ha uno suo.
left join lateral (select lower(u.name) as name from unit_members um join org_units u on u.tenant_id = um.tenant_id and u.id = um.unit_id
  where sqlc.arg(sort)::text = 'unit' and um.member_id = m.id and not u.archived and (um.valid_to is null or um.valid_to >= current_date)
  order by u.kind = 'company', um.is_primary desc, lower(u.name) limit 1) su on true
where m.status <> 'anonymized'
  and (m.display_name ilike sqlc.arg(pattern)::text or coalesce(m.email, '') ilike sqlc.arg(pattern)::text or coalesce(a.email, '') ilike sqlc.arg(pattern)::text)
  and (sqlc.narg(status)::text is null or m.status = sqlc.narg(status)::text)
  and (sqlc.narg(group_id)::uuid is null or exists (select 1 from group_members gm where gm.member_id = m.id and gm.group_id = sqlc.narg(group_id)::uuid))
  and (not sqlc.arg(no_group)::bool or not exists (select 1 from group_members gm
       join groups g on g.tenant_id = gm.tenant_id and g.id = gm.group_id where gm.member_id = m.id and g.system_kind is null))
  and (sqlc.narg(unit_id)::uuid is null or exists (select 1 from unit_members um
       join org_units u on u.tenant_id = um.tenant_id and u.id = um.unit_id
       where um.member_id = m.id and not u.archived and (um.valid_to is null or um.valid_to >= current_date) and um.unit_id in (select b.id from below b)))
order by case when not sqlc.arg(descending)::bool then su.name end asc nulls last, case when sqlc.arg(descending)::bool then su.name end desc nulls last,
  case when sqlc.arg(sort)::text = 'last_login' and not sqlc.arg(descending)::bool then a.last_login_at end asc nulls last,
  case when sqlc.arg(sort)::text = 'last_login' and sqlc.arg(descending)::bool then a.last_login_at end desc nulls last,
  case when sqlc.arg(sort)::text = 'name' and sqlc.arg(descending)::bool then lower(m.display_name) end desc,
  lower(m.display_name), m.id limit sqlc.arg(max_rows)::int;

-- name: GetMember :one
select m.id, m.display_name, coalesce(nullif(m.email, ''), a.email, '') as email, m.member_type, m.status,
       (m.account_id is not null)::bool as has_account, a.last_login_at, coalesce(a.password_hash is not null, false)::bool as has_password,
       exists (select 1 from account_identities ai where ai.account_id = m.account_id) as sso,
       coalesce(a.mfa_enabled_at is not null and a.mfa_secret_enc is not null, false)::bool as mfa,
       coalesce((select jsonb_agg(jsonb_build_object('id', r.id, 'name', r.name, 'key', r.key,
                   'assignment_id', ra.id, 'via_group', g.name,
                   'admin', r.permissions && array['*', 'tenant.admin'], 'expires_at', ra.expires_at) order by r.name, g.name)
                 from role_assignments ra
                 join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
                 left join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
                 where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
                   and assignment_active(ra.valid_from, ra.expires_at)
                   and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id)), '[]') as roles,
       coalesce((select jsonb_agg(jsonb_build_object('id', g.id, 'name', g.name, 'system', g.system_kind is not null, 'expires_at', gm.expires_at) order by g.system_kind nulls first, lower(g.name))
                 from group_members gm join groups g on g.tenant_id = gm.tenant_id and g.id = gm.group_id where gm.member_id = m.id), '[]') as groups,
       coalesce((select jsonb_agg(jsonb_build_object('id', u.id, 'name', u.name, 'kind', u.kind, 'primary', um.is_primary)
                   order by um.is_primary desc, lower(u.name))
                 from unit_members um join org_units u on u.tenant_id = um.tenant_id and u.id = um.unit_id
                 where um.member_id = m.id and not u.archived and (um.valid_to is null or um.valid_to >= current_date)), '[]') as units,
       case when true then (select max(i.expires_at) from invitations i where i.member_id = m.id and i.accepted_at is null and i.revoked_at is null and i.expires_at > now()) end as invite_expires_at,
       m.created_at, m.origin, m.suspended_source, m.access_until
from members m left join accounts a on a.id = m.account_id
where m.id = sqlc.arg(id) and m.status <> 'anonymized';

-- name: MemberUsage :one
select
	(select count(*) from sessions s join members x on x.account_id = s.account_id
	 where x.id = sqlc.arg(id) and s.expires_at > now() and (s.active_tenant_id = app_tenant() or s.active_tenant_id is null)) as sessions,
	(select count(*) from api_tokens where member_id = sqlc.arg(id) and expires_at > now()) as tokens,
	coalesce((select account_other_memberships(account_id, app_tenant()) > 0 or
	                 (select is_platform_admin from accounts where id = members.account_id)
	          from members where id = sqlc.arg(id)), false)::bool as other_tenants;

-- name: AccountIDByEmail :one
select id from accounts where lower(email) = sqlc.arg(email)::text;

-- name: InsertAccount :exec
insert into accounts (id, email, display_name) values (sqlc.arg(id), sqlc.arg(email), sqlc.arg(display_name));

-- name: MemberStatusByAccount :one
select status from members where account_id = sqlc.arg(account_id)::uuid;

-- name: InsertMember :exec
insert into members (tenant_id, id, account_id, display_name, email, member_type, status, access_until, access_until_set_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(account_id)::uuid, sqlc.arg(display_name), sqlc.arg(email)::text, sqlc.arg(member_type), sqlc.arg(status),
	sqlc.narg(access_until), sqlc.narg(set_by)::uuid);

-- name: InsertSupplierMember :execrows
insert into unit_members (tenant_id, unit_id, member_id)
select app_tenant(), id, sqlc.arg(member_id)::uuid from org_units where kind = 'supplier' and id::text = sqlc.arg(supplier_id)::text;

-- name: InsertNewMemberGroups :execrows
insert into group_members (tenant_id, group_id, member_id)
select app_tenant(), id, sqlc.arg(member_id)::uuid from groups where system_kind = 'all_members' or id = any(sqlc.arg(group_ids)::uuid[]);

-- name: RequesterRoleIDs :one
select coalesce(array_agg(id::text), '{}')::text[] from roles where key = 'requester';

-- name: InsertMemberRole :exec
insert into role_assignments (tenant_id, id, role_id, member_id) values (app_tenant(), sqlc.arg(id), sqlc.arg(role_id), sqlc.arg(member_id)::uuid);

-- name: MemberTypeForUpdate :one
select member_type, status from members where id = sqlc.arg(id) and status <> 'anonymized' for update;

-- name: RenameMember :exec
update members set display_name = sqlc.arg(display_name), updated_at = now() where id = sqlc.arg(id);

-- name: SetMemberType :exec
update members set member_type = sqlc.arg(member_type), updated_at = now() where id = sqlc.arg(id);

-- name: DeleteDirectRoles :exec
delete from role_assignments where member_id = sqlc.arg(member_id)::uuid and space_id is null and element_id is null and unit_id is null and discovery_id is null and config_kind is null;

-- name: DeleteDirectRolesByKey :exec
delete from role_assignments ra using roles r
where ra.member_id = sqlc.arg(member_id)::uuid and ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and r.tenant_id = ra.tenant_id and r.id = ra.role_id and r.key = sqlc.arg(key)::text;

-- name: InsertDirectRoleByKey :exec
insert into role_assignments (tenant_id, id, role_id, member_id)
select app_tenant(), sqlc.arg(id)::uuid, r.id, sqlc.arg(member_id)::uuid from roles r where r.key = sqlc.arg(key)::text
  and not exists (select 1 from role_assignments x where x.member_id = sqlc.arg(member_id)::uuid and x.role_id = r.id and x.space_id is null and x.element_id is null and x.unit_id is null and x.discovery_id is null and x.config_kind is null);

-- name: MemberAccountForUpdate :one
select account_id, status from members where id = sqlc.arg(id) for update;

-- name: SuspendMember :exec
update members set status = 'suspended', suspended_source = sqlc.arg(source)::text, updated_at = now() where id = sqlc.arg(id);

-- name: DeleteMemberTokens :execrows
delete from api_tokens where member_id = sqlc.arg(member_id);

-- name: RevokeMemberInvitations :exec
update invitations set revoked_at = now() where member_id = sqlc.arg(member_id) and accepted_at is null and revoked_at is null;

-- name: CloseTenantSessions :execrows
delete from sessions where account_id = sqlc.arg(account_id) and (active_tenant_id = app_tenant() or active_tenant_id is null);

-- name: CloseAllSessions :execrows
delete from sessions where account_id = sqlc.arg(account_id);

-- name: SuspendedMemberSource :one
select suspended_source from members where id = sqlc.arg(id) and status = 'suspended' for update;

-- name: ReactivateMember :exec
update members set status = 'active', suspended_source = null, updated_at = now() where id = sqlc.arg(id);

-- name: MemberAccountID :one
select account_id from members where id = sqlc.arg(id) and status <> 'anonymized';

-- name: AccountSharing :one
select account_other_memberships(sqlc.arg(account_id)::uuid, app_tenant()) as others, (select is_platform_admin from accounts where id = sqlc.arg(account_id)::uuid) as platform;

-- name: CountActiveAdmins :one
select count(*) from members m
where m.status = 'active' and m.account_id is not null
  and (m.access_until is null or m.access_until > now()) and exists (
	select 1 from role_assignments ra
	join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
	where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and r.permissions && array['*', 'tenant.admin']
	  and assignment_active(ra.valid_from, ra.expires_at)
	  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id));
