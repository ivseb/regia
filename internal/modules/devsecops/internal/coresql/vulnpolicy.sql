-- name: VulnPolicyRow :one
select matrix, dora_percent, exposed_percent, exposure_field, exposure_values, soon_days, auto_assign,
		exception_notice_days, max_exception_days, escalation, updated_at from vuln_policy;

-- name: GroupExists :one
select exists (select 1 from groups where id::text = $1);

-- name: SaveVulnPolicyRow :exec
insert into vuln_policy (tenant_id, matrix, dora_percent, exposed_percent, exposure_field, exposure_values, soon_days,
		auto_assign, exception_notice_days, max_exception_days, escalation, updated_by, updated_at)
values (app_tenant(), sqlc.arg(matrix), sqlc.arg(dora_percent), sqlc.arg(exposed_percent), sqlc.narg(exposure_field), sqlc.arg(exposure_values), sqlc.arg(soon_days),
		sqlc.arg(auto_assign), sqlc.arg(exception_notice_days), sqlc.arg(max_exception_days), sqlc.arg(escalation), sqlc.narg(updated_by), now())
on conflict (tenant_id) do update set matrix = excluded.matrix, dora_percent = excluded.dora_percent, exposed_percent = excluded.exposed_percent,
	  exposure_field = excluded.exposure_field, exposure_values = excluded.exposure_values, soon_days = excluded.soon_days,
	  auto_assign = excluded.auto_assign, exception_notice_days = excluded.exception_notice_days, max_exception_days = excluded.max_exception_days,
	  escalation = excluded.escalation, updated_by = excluded.updated_by, updated_at = now();

-- name: ResetFindingNoticeLevels :exec
update findings set notice_level = 0 where notice_level > 0;
