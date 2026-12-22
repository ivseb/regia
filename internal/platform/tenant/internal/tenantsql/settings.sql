-- name: TenantModules :many
select module, enabled from tenant_modules;

-- name: TenantModuleRows :many
select module, enabled, updated_at, updated_by from tenant_modules;

-- name: UpsertTenantModule :exec
insert into tenant_modules (tenant_id, module, enabled, updated_by)
values (app_tenant(), sqlc.arg(module), sqlc.arg(enabled), sqlc.arg(member_id)::uuid)
on conflict (tenant_id, module) do update set enabled = excluded.enabled, updated_by = excluded.updated_by, updated_at = now();

-- name: TenantLanguage :one
select locale from tenant_language;

-- name: MemberLanguage :one
select locale from members where id = sqlc.arg(id);

-- name: SetMemberLanguage :exec
update members set locale = sqlc.arg(locale), updated_at = now() where id = sqlc.arg(id);

-- name: ClearTenantLanguage :exec
delete from tenant_language;

-- name: UpsertTenantLanguage :exec
insert into tenant_language (tenant_id, locale, updated_by) values (app_tenant(), sqlc.arg(locale), sqlc.arg(member_id)::uuid)
on conflict (tenant_id) do update set locale = excluded.locale, updated_by = excluded.updated_by, updated_at = now();

-- name: TenantAppearance :one
select theme, font, updated_at, updated_by from tenant_appearance;

-- name: UpsertTenantAppearance :exec
insert into tenant_appearance (tenant_id, theme, font, updated_by) values (app_tenant(), sqlc.narg(theme), sqlc.narg(font), sqlc.arg(member_id)::uuid)
on conflict (tenant_id) do update set theme = excluded.theme, font = excluded.font, updated_by = excluded.updated_by, updated_at = now();
