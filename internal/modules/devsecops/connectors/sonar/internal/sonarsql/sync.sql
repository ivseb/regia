-- name: IntegrationActive :one
select active from integrations where id = $1 and kind = 'sonar';

-- name: ClaimSync :execrows
insert into connector_sync_state (tenant_id, integration_id, lease_until, last_started_at, last_status)
values (app_tenant(), sqlc.arg(integration_id), now() + make_interval(mins => sqlc.arg(minutes)::int), now(), 'running')
on conflict (tenant_id, integration_id) do update set lease_until = excluded.lease_until, last_started_at = now(), last_status = 'running'
where connector_sync_state.lease_until is null or connector_sync_state.lease_until < now();

-- name: InsertSyncRun :exec
insert into connector_sync_runs (tenant_id, id, integration_id, trigger, scope, status)
values (app_tenant(), sqlc.arg(id), sqlc.arg(integration_id), sqlc.arg(trigger), 'progetti associati', 'running');

-- name: DueIntegrations :many
select i.tenant_id::text as tenant_id, i.id::text as id from integrations i
left join connector_sync_state st on st.tenant_id = i.tenant_id and st.integration_id = i.id
where i.kind = 'sonar' and i.active
  and (st.next_run_at is null or st.next_run_at <= now())
  and (st.lease_until is null or st.lease_until < now())
order by st.next_run_at nulls first limit 20;

-- name: UpsertQuality :exec
insert into code_quality (tenant_id, repository_id, integration_id, project_key, branch, gate_status, conditions,
  bugs, vulnerabilities, hotspots, code_smells, coverage, duplications,
  reliability_rating, security_rating, maintainability_rating, security_review_rating, lines_of_code, analysis_at, url, read_at)
values (app_tenant(), sqlc.arg(repository_id), sqlc.arg(integration_id), sqlc.arg(project_key), sqlc.arg(branch), sqlc.arg(gate_status), sqlc.arg(conditions),
  sqlc.narg(bugs), sqlc.narg(vulnerabilities), sqlc.narg(hotspots), sqlc.narg(code_smells), sqlc.narg(coverage), sqlc.narg(duplications),
  sqlc.narg(reliability_rating), sqlc.narg(security_rating), sqlc.narg(maintainability_rating), sqlc.narg(security_review_rating),
  sqlc.narg(lines_of_code), sqlc.narg(analysis_at), sqlc.arg(url), now())
on conflict (tenant_id, repository_id) do update set integration_id = excluded.integration_id, project_key = excluded.project_key,
  branch = excluded.branch, gate_status = excluded.gate_status, conditions = excluded.conditions, bugs = excluded.bugs,
  vulnerabilities = excluded.vulnerabilities, hotspots = excluded.hotspots, code_smells = excluded.code_smells,
  coverage = excluded.coverage, duplications = excluded.duplications, reliability_rating = excluded.reliability_rating,
  security_rating = excluded.security_rating, maintainability_rating = excluded.maintainability_rating,
  security_review_rating = excluded.security_review_rating, lines_of_code = excluded.lines_of_code,
  analysis_at = excluded.analysis_at, url = excluded.url, read_at = now();

-- name: SyncInterval :one
select coalesce((config->>'interval_minutes')::int, 60)::int from integrations where id = $1;

-- name: FinishSyncState :exec
update connector_sync_state set lease_until = null, last_finished_at = now(), last_status = sqlc.arg(status), last_error = sqlc.arg(last_error),
  next_run_at = sqlc.arg(next_run_at) where integration_id = sqlc.arg(integration_id);

-- name: FinishSyncRun :exec
update connector_sync_runs set status = sqlc.arg(status), stats = sqlc.arg(stats), error = sqlc.arg(error), finished_at = now() where id = sqlc.arg(id);

-- name: PruneSyncRuns :exec
delete from connector_sync_runs where integration_id = sqlc.arg(integration_id) and id not in (
  select id from connector_sync_runs where integration_id = sqlc.arg(integration_id) order by started_at desc limit 50);

-- name: SyncRuns :many
select id, trigger, scope, status, stats, error, started_at, finished_at from connector_sync_runs
where integration_id = $1 order by started_at desc limit 30;
