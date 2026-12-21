-- name: Matrices :many
select id::text as id, coalesce(key, '')::text as key, name, description, is_default, appetite_score, likelihood_levels, impact_levels, score_bands
from risk_matrices
where (sqlc.narg(id)::uuid is null or id = sqlc.narg(id))
  and (sqlc.narg(ref)::text is null or key = sqlc.narg(ref) or id::text = sqlc.narg(ref))
order by is_default desc, name
limit sqlc.narg(max_rows)::int;

-- name: MatrixIDByKey :one
select id::text from risk_matrices where key = sqlc.arg(key)::text;

-- name: MatrixLevelsInUse :one
select count(*) from ext_risk where matrix_id = sqlc.arg(matrix_id) and (
	greatest(coalesce(inherent_likelihood, 0), coalesce(residual_likelihood, 0)) > sqlc.arg(max_likelihood)::int or
	greatest(coalesce(inherent_impact, 0), coalesce(residual_impact, 0)) > sqlc.arg(max_impact)::int);

-- name: HasOtherDefaultMatrix :one
select exists (select 1 from risk_matrices where is_default and key is distinct from sqlc.arg(key)::text);

-- name: ClearDefaultMatrix :exec
update risk_matrices set is_default = false where is_default and key is distinct from sqlc.arg(key)::text;

-- name: InsertMatrix :exec
insert into risk_matrices (tenant_id, id, key, name, description, is_default, appetite_score, likelihood_levels, impact_levels, score_bands, updated_by)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: UpdateMatrix :exec
update risk_matrices set name = $2, description = $3, is_default = $4, appetite_score = $5, likelihood_levels = $6,
	impact_levels = $7, score_bands = $8, updated_by = $9, updated_at = now() where id = $1;

-- name: Settings :one
select register_columns, contract_notice_days, review_notice_days, notification_warning_hours from risk_settings;

-- name: UpsertSettings :exec
insert into risk_settings (tenant_id, register_columns, contract_notice_days, review_notice_days, notification_warning_hours, updated_by)
values (app_tenant(), $1, $2, $3, $4, $5)
on conflict (tenant_id) do update set register_columns = excluded.register_columns, contract_notice_days = excluded.contract_notice_days,
  review_notice_days = excluded.review_notice_days, notification_warning_hours = excluded.notification_warning_hours,
  updated_by = excluded.updated_by, updated_at = now();

-- name: AcceptancePolicy :one
select id::text, name, rules from approval_policies where stage = $1 and active order by type_id nulls last limit 1;

-- name: ObjectRoleExists :one
select exists (select 1 from roles where key = sqlc.arg(key)::text and 'object' = any(scopes));

-- name: GovernanceBodyExists :one
select exists (select 1 from governance_bodies where kind = $1 and not archived);

-- name: ActiveMemberExists :one
select exists (select 1 from members where id::text = $1 and status = 'active');

-- name: UpdatePolicyRules :execrows
update approval_policies set rules = $2 where stage = $1 and active;

-- name: InsertPolicy :exec
insert into approval_policies (tenant_id, id, name, type_id, stage, rules)
values (app_tenant(), $1, 'Accettazione del rischio', (select id from element_types where key = sqlc.arg(type_key)), sqlc.arg(stage), sqlc.arg(rules));

-- name: Schemes :many
select id::text as id, key, name, outcome_name, reference, description, active, ordinal, definition from incident_schemes
where (sqlc.arg(only_active)::boolean = false or active)
order by ordinal, key;

-- name: UpsertScheme :one
insert into incident_schemes (tenant_id, id, key, name, outcome_name, reference, description, active, ordinal, definition, updated_by)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
on conflict (tenant_id, key) do update set name = excluded.name, outcome_name = excluded.outcome_name, reference = excluded.reference,
  description = excluded.description, active = excluded.active, ordinal = excluded.ordinal, definition = excluded.definition,
  updated_by = excluded.updated_by, updated_at = now()
returning id::text;
