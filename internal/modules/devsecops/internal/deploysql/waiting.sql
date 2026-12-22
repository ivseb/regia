-- name: ReleaseIDByVersion :one
select id::text as id from releases where service_id = sqlc.arg(service_id) and lower(version) = lower(sqlc.arg(version)::text) order by released_at desc limit 1;

-- name: WithdrawRelease :execrows
update releases set withdrawn_at = sqlc.arg(at) where service_id = sqlc.arg(service_id) and lower(version) = lower(sqlc.arg(version)::text) and withdrawn_at is null;

-- name: UpsertReleaseCandidate :one
insert into release_candidates (tenant_id, service_id, version, state, commit, change_id, approved_by, approved_at, pull_request, url, checks, planned_for, at)
values (app_tenant(), sqlc.arg(service_id), sqlc.arg(version), sqlc.arg(state), sqlc.arg(commit), sqlc.narg(change_id), sqlc.narg(approved_by), sqlc.narg(approved_at),
	sqlc.narg(pull_request), sqlc.narg(url), sqlc.arg(checks), sqlc.narg(planned_for), sqlc.arg(at))
on conflict (tenant_id, service_id, lower(version)) do update set state = excluded.state, commit = coalesce(nullif(excluded.commit, ''), release_candidates.commit),
	change_id = coalesce(excluded.change_id, release_candidates.change_id), approved_by = coalesce(excluded.approved_by, release_candidates.approved_by),
	approved_at = coalesce(excluded.approved_at, release_candidates.approved_at), pull_request = coalesce(excluded.pull_request, release_candidates.pull_request),
	url = coalesce(excluded.url, release_candidates.url), checks = case when excluded.checks = '[]'::jsonb then release_candidates.checks else excluded.checks end,
	planned_for = coalesce(excluded.planned_for, release_candidates.planned_for), at = excluded.at, received_at = now()
where release_candidates.at <= excluded.at
returning id::text as id, (xmax = 0)::boolean as inserted;

-- name: TakeReleaseCandidate :one
with del as (delete from release_candidates where service_id = sqlc.arg(service_id) and lower(version) = lower(sqlc.arg(version)::text) returning *)
select coalesce(c.number, '')::text as number, coalesce(c.provisional, false)::boolean as provisional, del.commit, del.approved_by, del.approved_at, del.pull_request, del.planned_for
from del left join changes c on c.tenant_id = del.tenant_id and c.id = del.change_id;

-- name: SetChangeProvisional :exec
update changes set provisional = sqlc.arg(provisional) where id = sqlc.arg(id) and provisional <> sqlc.arg(provisional);

-- name: MarkTemporaryEnvironment :exec
update environments e set temporary = true, branch = coalesce(nullif(sqlc.arg(branch)::text, ''), branch), expires_at = coalesce(sqlc.narg(expires_at), expires_at)
where e.id = sqlc.arg(id) and (e.temporary or not exists (select 1 from deployments x where x.environment_id = e.id));

-- name: EnvironmentNameAndProduction :one
select name, is_production from environments where id = $1;

-- name: DeploymentAlreadyDone :one
select exists (select 1 from deployments_live where service_id = sqlc.arg(service_id) and environment_id = sqlc.arg(environment_id) and status in ('succeeded', 'running')
	and (started_at >= sqlc.arg(at) or lower(version) = lower(sqlc.arg(version)::text) and started_at = (select max(x.started_at) from deployments_live x where x.service_id = sqlc.arg(service_id) and x.environment_id = sqlc.arg(environment_id) and x.status in ('succeeded', 'running'))));

-- name: UpsertWaitingDeployment :one
insert into deployments_waiting (tenant_id, service_id, environment_id, version, source, external_ref, change_id, requested_by, approved_by, approved_at, note, at)
values (app_tenant(), sqlc.arg(service_id), sqlc.arg(environment_id), sqlc.arg(version), sqlc.arg(source), sqlc.arg(external_ref), sqlc.narg(change_id), sqlc.narg(requested_by),
	sqlc.narg(approved_by), sqlc.narg(approved_at), sqlc.arg(note), sqlc.arg(at))
on conflict (tenant_id, service_id, environment_id) do update set version = excluded.version, source = excluded.source, external_ref = excluded.external_ref,
	change_id = excluded.change_id, requested_by = excluded.requested_by, approved_by = excluded.approved_by, approved_at = excluded.approved_at,
	note = excluded.note, at = excluded.at, received_at = now()
where deployments_waiting.at <= excluded.at
returning id::text as id, (xmax = 0)::boolean as inserted;

-- name: ClearWaitingDeployments :exec
delete from deployments_waiting where service_id = sqlc.arg(service_id) and environment_id = sqlc.arg(environment_id)
	and ((sqlc.arg(external_ref)::text <> '' and external_ref = sqlc.arg(external_ref)::text) or (sqlc.arg(status)::text in ('succeeded', 'running') and (lower(version) = lower(sqlc.arg(version)::text) or at <= sqlc.arg(at))));

-- name: RetireInstallationByPipeline :one
update installations i set retired_at = sqlc.arg(at), retired_by = null, retired_note = 'Detto dalla pipeline', updated_at = now()
where i.service_id = sqlc.arg(service_id) and i.environment_id = sqlc.arg(environment_id) and i.retired_at is null
  and not exists (select 1 from deployments d where d.service_id = sqlc.arg(service_id) and d.environment_id = sqlc.arg(environment_id) and d.status in ('succeeded', 'running') and d.started_at > sqlc.arg(at))
returning i.id::text as id;

-- name: DeleteWaitingBefore :exec
delete from deployments_waiting where service_id = $1 and environment_id = $2 and at <= $3;
