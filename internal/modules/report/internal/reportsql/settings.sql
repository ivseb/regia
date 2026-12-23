-- name: TenantTimezone :one
select coalesce((select default_timezone from tenants where id = app_tenant()), 'Europe/Rome')::text;

-- name: GetReportSettings :one
select frequency, reminder_days, phases, regulatory, updated_at from report_settings;

-- name: PutReportSettings :exec
insert into report_settings (tenant_id, frequency, reminder_days, phases, regulatory, updated_by, updated_at)
values (app_tenant(), sqlc.arg(frequency), sqlc.arg(reminder_days), sqlc.arg(phases), sqlc.arg(regulatory), sqlc.narg(updated_by), now())
on conflict (tenant_id) do update set frequency = excluded.frequency, reminder_days = excluded.reminder_days,
    phases = excluded.phases, regulatory = excluded.regulatory, updated_by = excluded.updated_by, updated_at = now();

-- name: EnsureReportSettings :exec
insert into report_settings (tenant_id) values (app_tenant()) on conflict (tenant_id) do nothing;

-- name: RemapReportPhases :exec
update report_settings s set phases = (select array_agg(coalesce(@phases::jsonb ->> lower(p), p) order by n) from unnest(s.phases) with ordinality u(p, n))
where exists (select 1 from unnest(s.phases) p where @phases::jsonb ? lower(p));
