-- name: LoadSettings :one
select risk_levels, max_exception_days, expiry_notice_days, owner_from from requirement_settings;

-- name: SaveSettings :exec
insert into requirement_settings (tenant_id, risk_levels, max_exception_days, expiry_notice_days, owner_from, updated_by)
values (app_tenant(), $1, $2, $3, $5, sqlc.narg(updated_by))
on conflict (tenant_id) do update set risk_levels = excluded.risk_levels, max_exception_days = excluded.max_exception_days,
  expiry_notice_days = excluded.expiry_notice_days, owner_from = excluded.owner_from, updated_by = excluded.updated_by, updated_at = now();

-- name: ExceptionPolicy :one
select id::text as id, name, rules from approval_policies where stage = $1 and active order by type_id nulls last limit 1;

-- name: GovernanceBodyExists :one
select exists (select 1 from governance_bodies where kind = $1 and not archived);

-- name: ActiveMemberExists :one
select exists (select 1 from members where id::text = $1 and status = 'active');

-- name: UpdateExceptionPolicy :execrows
update approval_policies set rules = $2 where stage = $1 and active;

-- name: InsertExceptionPolicy :exec
insert into approval_policies (tenant_id, id, name, type_id, stage, rules)
values (app_tenant(), $1, 'Approvazione delle deroghe', (select id from element_types where key = sqlc.arg(type_key)::text), $2, $3);
