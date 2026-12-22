-- name: Settings :one
select config, version from continuity_settings;

-- name: SettingsAuthor :one
select case when true then (select m.display_name from members m where m.id = cs.updated_by) end as updated_by, cs.updated_at from continuity_settings cs;

-- name: LockSettingsVersion :one
select version from continuity_settings for update;

-- name: UpdateSettings :exec
update continuity_settings set config = sqlc.arg(config), version = sqlc.arg(version), updated_by = sqlc.narg(updated_by), updated_at = now();

-- name: InsertSettingsVersion :exec
insert into continuity_settings_versions (tenant_id, version, config, created_by) values (app_tenant(), sqlc.arg(version), sqlc.arg(config), sqlc.narg(created_by));

-- name: SeedSettingsVersion :exec
insert into continuity_settings_versions (tenant_id, version, config, created_by) values (app_tenant(), 1, sqlc.arg(config), sqlc.narg(created_by))
on conflict do nothing;

-- name: SettingsVersions :many
select v.version, m.display_name as created_by, v.created_at, v.config from continuity_settings_versions v
left join members m on m.tenant_id = v.tenant_id and m.id = v.created_by order by v.version desc limit 100;

-- name: InsertSettings :execrows
insert into continuity_settings (tenant_id, version, config, updated_by) values (app_tenant(), 1, sqlc.arg(config), sqlc.narg(updated_by))
on conflict do nothing;

-- name: Ready :one
select (exists (select 1 from element_types where key = sqlc.arg(type_key)::text) and exists (select 1 from continuity_settings))::bool as ready;
