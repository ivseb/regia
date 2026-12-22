-- name: IntegrationActive :one
select active from integrations where id = $1 and kind = 'github';

-- name: ClaimSyncLease :execrows
insert into connector_sync_state (tenant_id, integration_id, lease_until, last_started_at, last_status)
values (app_tenant(), $1, now() + make_interval(mins => sqlc.arg(lease_minutes)::int), now(), 'running')
on conflict (tenant_id, integration_id) do update set lease_until = excluded.lease_until, last_started_at = now(), last_status = 'running'
where connector_sync_state.lease_until is null or connector_sync_state.lease_until < now();

-- name: InsertSyncRun :exec
insert into connector_sync_runs (tenant_id, id, integration_id, trigger, scope, status)
values (app_tenant(), $1, $2, $3, $4, 'running');

-- name: DueIntegrations :many
select i.tenant_id::text as tenant_id, i.id::text as id from integrations i
left join connector_sync_state st on st.tenant_id = i.tenant_id and st.integration_id = i.id
where i.kind = 'github' and i.active
  and (st.next_run_at is null or st.next_run_at <= now())
  and (st.lease_until is null or st.lease_until < now())
order by st.next_run_at nulls first limit 20;

-- name: RunSyncNow :exec
update connector_sync_state set next_run_at = now() where integration_id = $1;

-- name: SyncStateCursors :one
select cursors from connector_sync_state where integration_id = $1;

-- name: SetRepositoryError :exec
update connector_repositories set last_error = $2, updated_at = now() where id = $1;

-- name: IntegrationIntervalMinutes :one
select coalesce((config->>'interval_minutes')::int, 30)::int from integrations where id = $1;

-- name: FinishSyncState :exec
update connector_sync_state set lease_until = null, last_finished_at = now(), last_status = sqlc.arg(status)::text, last_error = sqlc.narg(last_error)::text,
  rate_limit = coalesce(sqlc.narg(rate_limit)::jsonb, rate_limit), cursors = coalesce(sqlc.narg(cursors)::jsonb, cursors),
  next_run_at = case when sqlc.arg(keep_next)::boolean then next_run_at else sqlc.arg(next_run_at)::pg_catalog.timestamptz end
where integration_id = sqlc.arg(integration_id)::uuid;

-- name: FinishSyncRun :exec
update connector_sync_runs set status = $2, stats = $3, error = $4, finished_at = now() where id = $1;

-- name: PruneSyncRuns :exec
delete from connector_sync_runs where integration_id = sqlc.arg(integration_id)::uuid and id not in (
  select id from connector_sync_runs where integration_id = sqlc.arg(integration_id)::uuid order by started_at desc limit 50);

-- name: ListSyncRuns :many
select id, trigger, scope, status, stats, error, started_at, finished_at from connector_sync_runs
where integration_id = $1 order by started_at desc limit 30;

-- name: SaveRepositoryCursors :exec
update connector_repositories set cursors = $2, last_synced_at = now(), last_error = null, updated_at = now() where id = $1;

-- name: ExtendSyncLease :exec
update connector_sync_state set lease_until = now() + make_interval(mins => sqlc.arg(lease_minutes)::int) where integration_id = $1;

-- name: IntegrationTenant :one
select (case when true then connector_integration_tenant(sqlc.arg(integration_id)::uuid, 'github')::text end) as tenant_id;

-- name: RecordDelivery :execrows
insert into inbound_deliveries (tenant_id, integration_id, delivery_id) values (app_tenant(), $1, $2) on conflict do nothing;

-- name: PruneDeliveries :exec
delete from inbound_deliveries where integration_id = $1 and received_at < now() - interval '30 days';

-- name: IntegrationActiveByID :one
select active from integrations where id = $1;

-- name: ConfirmedRepositoryByExternalID :one
select id from connector_repositories where integration_id = $1 and external_id = $2 and mapping_status = 'confirmed';

-- name: ActiveRepositoryByName :one
select r.integration_id::text as integration_id, r.full_name, r.default_branch from connector_repositories r
join integrations i on i.tenant_id = r.tenant_id and i.id = r.integration_id and i.active and i.kind = 'github'
where lower(r.full_name) = lower($1) and r.missing_since is null and not r.archived limit 1;

-- name: SetRepositoryRole :exec
update connector_repositories set repository_role = sqlc.arg(role)::text, documentation_checks = sqlc.arg(checks)::boolean, cursors = '{}'::jsonb, updated_at = now()
where id = sqlc.arg(id)::uuid and (repository_role, documentation_checks) is distinct from (sqlc.arg(role)::text, sqlc.arg(checks)::boolean);

-- name: RepositoryBindingCurrent :one
select (mapping_status = 'confirmed' and repository_role = sqlc.arg(role)::text and documentation_checks = sqlc.arg(checks)::boolean
  and service_name = sqlc.arg(service_name)::text and full_name = sqlc.arg(full_name)::text
  and application_element_id is not distinct from sqlc.arg(application_id)::uuid)::boolean as current
from connector_repositories where id = sqlc.arg(id)::uuid for update;
