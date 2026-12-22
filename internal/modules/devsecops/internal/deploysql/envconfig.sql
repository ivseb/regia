-- name: EnvironmentConfigs :many
select e.id::text as id, e.name, e.is_production, e.ordinal, e.kind, e.ignored, e.aliases,
		(select count(distinct d.service_id)::int from deployments_live d where d.tenant_id = e.tenant_id and d.environment_id = e.id) as services,
		case when true then (select max(d.started_at) from deployments d where d.tenant_id = e.tenant_id and d.environment_id = e.id) end as last_deploy
	from environments e order by e.ignored, e.ordinal, e.name;

-- name: DurableBranches :one
select durable_branches from devsecops_settings;

-- name: BranchSettings :one
select durable_branches, branch_days from devsecops_settings;

-- name: SaveBranchSettings :one
insert into devsecops_settings (tenant_id, runtimes, durable_branches, branch_days, updated_by, updated_at)
values (app_tenant(), sqlc.arg(runtimes), sqlc.arg(durable_branches), coalesce(nullif(sqlc.arg(days)::int, 0), sqlc.arg(default_days)::int), sqlc.narg(updated_by), now())
on conflict (tenant_id) do update set durable_branches = excluded.durable_branches, branch_days = coalesce(nullif(sqlc.arg(days)::int, 0), devsecops_settings.branch_days),
	updated_by = excluded.updated_by, updated_at = now() returning branch_days;

-- name: EnvironmentSeen :one
select e.ignored, exists (select 1 from deployments d where d.service_id = sqlc.arg(service_id) and d.environment_id = e.id) as seen
from environments e where e.id = sqlc.arg(id);

-- name: DeclareScanDeployment :exec
insert into deployments (tenant_id, id, application_element_id, environment_id, version, status, started_at, finished_at,
		external_ref, service_id, digest, source)
values (app_tenant(), sqlc.arg(id), sqlc.narg(application_id), sqlc.arg(environment_id), sqlc.arg(version), 'succeeded', sqlc.arg(at), sqlc.arg(at), sqlc.arg(external_ref), sqlc.arg(service_id), sqlc.narg(digest), 'pipeline')
on conflict do nothing;
