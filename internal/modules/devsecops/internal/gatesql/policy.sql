-- name: Policies :many
select id, environment, mode, rules, override_enabled, override_hours, updated_at
from gate_policies order by (environment = '*'), environment;

-- name: PolicyEnvironments :many
select id, environment from gate_policies order by environment;

-- name: CurrentPolicy :one
select version, mode, rules, override_enabled, override_hours, updated_by, updated_at
from gate_policies where environment = $1 for update;

-- name: NextPolicyVersion :one
select (coalesce(max(version), 0) + 1)::int from gate_policy_versions where environment = $1;

-- name: UpsertPolicy :one
insert into gate_policies (tenant_id, id, environment, mode, rules, override_enabled, override_hours, updated_by, updated_at, version)
values (app_tenant(), sqlc.arg(id), sqlc.arg(environment), sqlc.arg(mode), sqlc.arg(rules), sqlc.arg(override_enabled), sqlc.arg(override_hours), sqlc.narg(updated_by), now(), sqlc.arg(version))
on conflict (tenant_id, environment) do update set mode = excluded.mode, rules = excluded.rules,
  override_enabled = excluded.override_enabled, override_hours = excluded.override_hours, updated_by = excluded.updated_by, updated_at = now(), version = excluded.version
returning id;

-- name: DeletePolicy :exec
delete from gate_policies where environment = $1;

-- name: ArchivePolicyVersion :exec
insert into gate_policy_versions (tenant_id, environment, version, mode, rules, override_enabled, override_hours, created_by, created_at, replaced_by, replaced_at, removed)
values (app_tenant(), sqlc.arg(environment), sqlc.arg(version), sqlc.arg(mode), sqlc.arg(rules), sqlc.arg(override_enabled), sqlc.arg(override_hours), sqlc.narg(created_by), sqlc.arg(created_at), sqlc.narg(replaced_by), now(), sqlc.arg(removed))
on conflict (tenant_id, environment, version) do nothing;

-- name: ApproverPolicyRules :one
select rules from approval_policies where stage = $1 and active order by type_id nulls last limit 1;

-- name: MemberDisplayName :one
select display_name from members where id::text = $1;

-- name: RoleName :one
select name from roles where key = sqlc.arg(key)::text;

-- name: MemberIsActive :one
select exists (select 1 from members where id::text = $1 and status = 'active');

-- name: ObjectRoleExists :one
select exists (select 1 from roles where key = sqlc.arg(key)::text and 'object' = any(scopes));

-- name: DeleteApproverPolicy :exec
delete from approval_policies where stage = $1;

-- name: UpdateApproverPolicy :execrows
update approval_policies set rules = $2, active = true where stage = $1;

-- name: InsertApproverPolicy :exec
insert into approval_policies (tenant_id, id, name, type_id, stage, rules)
values (app_tenant(), $1, 'Approvazione degli override del gate', null, $2, $3);
