-- name: InstanceUsed :one
select (exists(select from tenants) or exists(select from accounts))::bool as used;

-- name: InsertTenant :exec
insert into tenants (id, slug, name, base_currency) values (sqlc.arg(id), sqlc.arg(slug), sqlc.arg(name), sqlc.arg(base_currency));

-- name: InsertTenantLanguage :exec
insert into tenant_language (tenant_id, locale) values (sqlc.arg(tenant_id), sqlc.arg(locale));

-- name: InsertAllMembersGroup :exec
insert into groups (tenant_id, id, name, system_kind) values (sqlc.arg(tenant_id), sqlc.arg(id), sqlc.arg(name), 'all_members');

-- name: InsertCompanyUnit :exec
insert into org_units (tenant_id, name, kind, member_role_id)
select sqlc.arg(tenant_id), sqlc.arg(name), 'company', id from roles where tenant_id = sqlc.arg(tenant_id) and key = 'company_member';

-- name: InsertAdminMember :exec
insert into members (tenant_id, id, account_id, display_name, email)
values (sqlc.arg(tenant_id), sqlc.arg(id), sqlc.arg(account_id)::uuid, sqlc.arg(display_name), sqlc.arg(email)::text);

-- name: InsertMemberOfType :exec
insert into members (tenant_id, id, account_id, display_name, email, member_type)
values (sqlc.arg(tenant_id), sqlc.arg(id), sqlc.arg(account_id)::uuid, sqlc.arg(display_name), sqlc.arg(email)::text, sqlc.arg(member_type));

-- name: InsertGroupMember :exec
insert into group_members (tenant_id, group_id, member_id) values (sqlc.arg(tenant_id), sqlc.arg(group_id), sqlc.arg(member_id)::uuid);

-- name: AddToAllMembersGroup :exec
insert into group_members (tenant_id, group_id, member_id)
select tenant_id, id, sqlc.arg(member_id)::uuid from groups where tenant_id = sqlc.arg(tenant_id)::uuid and system_kind = 'all_members';

-- name: AddToGroupsByName :exec
insert into group_members (tenant_id, group_id, member_id)
select sqlc.arg(tenant_id), id, sqlc.arg(member_id)::uuid from groups where system_kind = 'all_members' or name = any(sqlc.arg(names)::text[]);

-- name: AddToUnits :exec
insert into unit_members (tenant_id, unit_id, member_id)
select sqlc.arg(tenant_id), id, sqlc.arg(member_id)::uuid from org_units
where kind <> 'supplier' and (code = any(sqlc.arg(units)::text[]) or name = any(sqlc.arg(units)::text[])) on conflict do nothing;

-- name: InsertAdminAssignment :exec
insert into role_assignments (tenant_id, id, role_id, member_id) values (sqlc.arg(tenant_id), sqlc.arg(id), sqlc.arg(role_id), sqlc.arg(member_id)::uuid);

-- name: AssignRoleByKey :execrows
insert into role_assignments (tenant_id, id, role_id, member_id)
select sqlc.arg(tenant_id), sqlc.arg(id), id, sqlc.arg(member_id)::uuid from roles where key = sqlc.arg(key)::text;

-- name: TenantIDBySlug :one
select id from tenants where slug = sqlc.arg(slug);

-- name: TenantAdminBySlug :one
select t.id as tenant_id, ra.member_id::uuid as member_id from tenants t
join roles r on r.tenant_id = t.id and r.key = 'tenant_admin'
join role_assignments ra on ra.tenant_id = t.id and ra.role_id = r.id and ra.member_id is not null
	and ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
where t.slug = sqlc.arg(slug) order by ra.created_at limit 1;

-- name: AdminRoleID :one
select id from roles where key = 'tenant_admin';

-- name: RenameTenant :exec
update tenants set name = sqlc.arg(name), updated_at = now() where id = sqlc.arg(id);

-- name: SetTenantStatus :exec
update tenants set status = sqlc.arg(status), updated_at = now() where id = sqlc.arg(id);

-- name: LockTenant :one
select name, status from tenants where id = sqlc.arg(id) for update;

-- name: ListTenants :many
select t.id, t.slug, t.name, t.base_currency, t.created_at,
	coalesce((select l.locale from tenant_language l where l.tenant_id = t.id), '')::text as language,
	(select count(*) from members m where m.tenant_id = t.id) as members, t.status
from tenants t order by t.created_at desc, t.slug;

-- name: ActiveTenants :many
select id, slug, name from tenants where status = 'active' order by name, slug;

-- name: InstanceEmpty :one
select (not exists(select from tenants) and not exists(select from accounts))::bool as empty;

-- name: ShareLockTenantStatus :one
select status from tenants where id = sqlc.arg(id) for share;

-- name: LockTenantForDelete :one
select t.slug, t.name, t.status, (select count(*) from members m where m.tenant_id = t.id)::int as members
from tenants t where t.id = sqlc.arg(id) for update of t;

-- name: AllowLongDelete :exec
select set_config('statement_timeout', sqlc.arg(limit_ms)::text, true);

-- name: DeleteTenant :exec
delete from tenants where id = sqlc.arg(id);

-- name: InsertTenantDeletion :exec
insert into tenant_deletions (former_id, slug, name, members, deleted_by)
values (sqlc.arg(former_id), sqlc.arg(slug), sqlc.arg(name), sqlc.arg(members), sqlc.arg(deleted_by)::uuid);

-- name: ListTenantDeletions :many
select d.former_id, d.slug, d.name, d.members, d.deleted_at, coalesce(nullif(a.display_name, ''), a.email::text, '')::text as deleted_by
from tenant_deletions d left join accounts a on a.id = d.deleted_by order by d.deleted_at desc;
