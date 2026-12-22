-- name: ModuleConfigured :one
select exists (select 1 from element_types where key = sqlc.arg(control_type));

-- name: LoadSettings :one
select expiry_notice_days, default_validity_days, process_types, recomputed_at from grc_settings;

-- name: SaveSettings :exec
insert into grc_settings (tenant_id, expiry_notice_days, default_validity_days, process_types, updated_by)
values (app_tenant(), sqlc.arg(expiry_notice_days), sqlc.arg(default_validity_days), sqlc.arg(process_types), sqlc.narg(updated_by))
on conflict (tenant_id) do update set expiry_notice_days = excluded.expiry_notice_days,
  default_validity_days = excluded.default_validity_days, process_types = excluded.process_types,
  updated_by = excluded.updated_by, updated_at = now();

-- name: OwnFrameworkExists :one
select exists (select 1 from frameworks where owner_tenant_id = app_tenant() and key = sqlc.arg(key));

-- name: InsertStarterSettings :exec
insert into grc_settings (tenant_id, expiry_notice_days, default_validity_days, process_types)
values (app_tenant(), sqlc.arg(expiry_notice_days), sqlc.arg(default_validity_days), sqlc.arg(process_types)) on conflict do nothing;
