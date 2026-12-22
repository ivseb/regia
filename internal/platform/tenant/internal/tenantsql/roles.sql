-- name: InsertSystemRole :exec
insert into roles (tenant_id, id, key, name, permissions, delegable)
values (sqlc.arg(tenant_id), sqlc.arg(id), sqlc.arg(key)::text, sqlc.arg(name), sqlc.arg(permissions), sqlc.arg(delegable));

-- name: InsertImplicitUnitRole :exec
insert into roles (tenant_id, key, name, permissions, scopes, delegable)
values (sqlc.arg(tenant_id), sqlc.arg(key)::text, sqlc.arg(name), sqlc.arg(permissions), '{unit}', sqlc.arg(delegable));

-- name: InsertSupplierRole :exec
insert into roles (tenant_id, key, name, scopes) values (sqlc.arg(tenant_id), sqlc.arg(key)::text, sqlc.arg(name), '{object}');

-- name: InsertUnitRole :exec
insert into roles (tenant_id, key, name, permissions, scopes, delegable)
values (sqlc.arg(tenant_id), sqlc.arg(key)::text, sqlc.arg(name), sqlc.arg(permissions), '{unit}', true);

-- name: EnsureSystemRole :exec
insert into roles (tenant_id, id, key, name, permissions) values (app_tenant(), sqlc.arg(id), sqlc.arg(key)::text, sqlc.arg(name), sqlc.arg(permissions))
on conflict (tenant_id, key) where key is not null do nothing;

-- name: EnsureConfigManagerRole :exec
insert into roles (tenant_id, key, name, permissions, scopes, config_area)
values (app_tenant(), sqlc.arg(key)::text, sqlc.arg(name), sqlc.arg(permissions), '{org}', sqlc.arg(area)::text)
on conflict (tenant_id, key) where key is not null do nothing;

-- name: EnsureConfigObjectRole :exec
insert into roles (tenant_id, key, name, permissions, scopes, config_area)
values (app_tenant(), sqlc.arg(key)::text, sqlc.arg(name), '{}', '{config}', sqlc.arg(area)::text)
on conflict (tenant_id, key) where key is not null do nothing;

-- name: EnsureDiscoveryRole :exec
insert into roles (tenant_id, key, name, permissions, scopes)
values (app_tenant(), sqlc.arg(key)::text, sqlc.arg(name), '{}', '{discovery}')
on conflict (tenant_id, key) where key is not null do nothing;

-- name: EnsureExternalReviewerRole :exec
insert into roles (tenant_id, key, name, permissions, scopes, external_org, expiry_max_days)
values (app_tenant(), sqlc.arg(key)::text, sqlc.arg(name), sqlc.arg(permissions), '{org}', true, sqlc.arg(expiry_max_days)::integer)
on conflict (tenant_id, key) where key is not null do nothing;

-- name: HasAuditorRole :one
select exists (
	select 1 from role_assignments ra
	join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
	where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and r.key = 'auditor'
	  and assignment_active(ra.valid_from, ra.expires_at)
	  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, sqlc.arg(member_id)))::bool as has;
