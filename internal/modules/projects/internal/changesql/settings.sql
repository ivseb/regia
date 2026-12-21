-- name: GetSettings :one
select default_template, auto_from_request, programs_enabled, progress_method, tolerance_days, tolerance_budget_pct::float8,
    coalesce(budget_tranches, false) as budget_tranches from project_settings;

-- name: ProjectRoles :many
select r.key::text as key, r.name, pr.required, pr.inherit_from_request from project_roles pr
    join roles r on r.tenant_id = pr.tenant_id and r.id = pr.role_id order by pr.ordinal, r.name;

-- name: AvailableRoles :many
select key::text as key, name from roles where 'object' = any(scopes) and key is not null order by name;

-- name: SaveSettings :exec
insert into project_settings (tenant_id, default_template, auto_from_request, programs_enabled, progress_method,
    tolerance_days, tolerance_budget_pct, updated_by, budget_tranches)
    values (app_tenant(),
      coalesce(sqlc.narg(default_template)::text, 'mixed'),
      coalesce(sqlc.narg(auto_from_request)::bool, true),
      coalesce(sqlc.narg(programs_enabled)::bool, false),
      coalesce(sqlc.narg(progress_method)::text, 'weighted_estimate'),
      coalesce(sqlc.narg(tolerance_days)::int, 10),
      coalesce(sqlc.narg(tolerance_budget_pct)::float8, 5), sqlc.narg(updated_by), sqlc.narg(budget_tranches)::bool)
    on conflict (tenant_id) do update set
      default_template = coalesce(sqlc.narg(default_template)::text, project_settings.default_template),
      auto_from_request = coalesce(sqlc.narg(auto_from_request)::bool, project_settings.auto_from_request),
      programs_enabled = coalesce(sqlc.narg(programs_enabled)::bool, project_settings.programs_enabled),
      progress_method = coalesce(sqlc.narg(progress_method)::text, project_settings.progress_method),
      tolerance_days = coalesce(sqlc.narg(tolerance_days)::int, project_settings.tolerance_days),
      tolerance_budget_pct = coalesce(sqlc.narg(tolerance_budget_pct)::float8, project_settings.tolerance_budget_pct),
      budget_tranches = coalesce(sqlc.narg(budget_tranches)::bool, project_settings.budget_tranches),
      updated_by = sqlc.narg(updated_by), updated_at = now();

-- name: ClearRoles :exec
delete from project_roles;

-- name: AddRole :execrows
insert into project_roles (tenant_id, role_id, required, inherit_from_request, ordinal)
    select app_tenant(), id, @required::bool, @inherit_from_request::bool, @ordinal::int from roles where key = @role_key::text on conflict do nothing;
