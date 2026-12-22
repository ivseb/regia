-- name: DevsecopsSettings :one
select production_envs, stale_days, change_field, runtimes, updated_at from devsecops_settings;

-- name: CustomFieldExists :one
select exists (select 1 from field_defs where key = $1);

-- name: SaveDevsecopsSettings :exec
insert into devsecops_settings (tenant_id, production_envs, stale_days, change_field, runtimes, updated_by, updated_at)
values (app_tenant(), sqlc.arg(production_envs), sqlc.arg(stale_days), sqlc.narg(change_field), sqlc.arg(runtimes), sqlc.narg(updated_by), now())
on conflict (tenant_id) do update set production_envs = excluded.production_envs, stale_days = excluded.stale_days,
change_field = excluded.change_field, runtimes = excluded.runtimes, updated_by = excluded.updated_by, updated_at = now();

-- name: AdvisoryLock :exec
select pg_advisory_xact_lock(hashtextextended(sqlc.arg(key)::text, 21));
