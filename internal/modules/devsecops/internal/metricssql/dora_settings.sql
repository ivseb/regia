-- name: DoraSettingsGet :one
select failure_window_hours, hotfix_words, lead_time_start, thresholds, fact_days, updated_at from dora_settings;

-- name: DoraSettingsSave :exec
insert into dora_settings (tenant_id, failure_window_hours, hotfix_words, lead_time_start, thresholds, fact_days, updated_by, updated_at)
values (app_tenant(), sqlc.arg(failure_window_hours), sqlc.arg(hotfix_words), sqlc.arg(lead_time_start), sqlc.arg(thresholds), sqlc.arg(fact_days), sqlc.narg(updated_by), now())
on conflict (tenant_id) do update set failure_window_hours = excluded.failure_window_hours, hotfix_words = excluded.hotfix_words,
lead_time_start = excluded.lead_time_start, thresholds = excluded.thresholds, fact_days = excluded.fact_days,
updated_by = excluded.updated_by, updated_at = now();
