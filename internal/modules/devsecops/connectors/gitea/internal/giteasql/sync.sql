-- name: IntegrationActive :one
select active from integrations where id = $1 and kind = 'gitea';

-- name: ClaimSyncState :execrows
insert into connector_sync_state (tenant_id, integration_id, lease_until, last_started_at, last_status)
values (app_tenant(), sqlc.arg(integration_id), now() + make_interval(mins => sqlc.arg(lease_minutes)), now(), 'running')
on conflict (tenant_id, integration_id) do update set lease_until = excluded.lease_until, last_started_at = now(), last_status = 'running'
where connector_sync_state.lease_until is null or connector_sync_state.lease_until < now();

-- name: InsertSyncRun :exec
insert into connector_sync_runs (tenant_id, id, integration_id, trigger, scope, status)
values (app_tenant(), sqlc.arg(id), sqlc.arg(integration_id), sqlc.arg(trigger), sqlc.arg(scope), 'running');

-- name: DueIntegrations :many
select i.tenant_id::text as tenant_id, i.id::text as id from integrations i
left join connector_sync_state st on st.tenant_id = i.tenant_id and st.integration_id = i.id
where i.kind = 'gitea' and i.active
  and (st.next_run_at is null or st.next_run_at <= now())
  and (st.lease_until is null or st.lease_until < now())
order by st.next_run_at nulls first limit 20;

-- name: ExpediteSync :exec
update connector_sync_state set next_run_at = now() where integration_id = $1;

-- name: IntegrationInterval :one
select coalesce((config->>'interval_minutes')::int, 30)::int from integrations where id = $1;

-- name: FinishSyncState :exec
update connector_sync_state set lease_until = null, last_finished_at = now(), last_status = sqlc.arg(status)::text, last_error = sqlc.narg(error),
  rate_limit = coalesce(sqlc.narg(rate_limit)::jsonb, rate_limit), next_run_at = case when sqlc.arg(keep_next)::bool then next_run_at else sqlc.arg(next_run_at)::pg_catalog.timestamptz end
where integration_id = sqlc.arg(integration_id);

-- name: FinishSyncRun :exec
update connector_sync_runs set status = sqlc.arg(status), stats = sqlc.arg(stats), error = sqlc.narg(error), finished_at = now() where id = sqlc.arg(id);

-- name: PruneSyncRuns :exec
delete from connector_sync_runs where integration_id = sqlc.arg(integration_id)::uuid and id not in (
  select id from connector_sync_runs where integration_id = sqlc.arg(integration_id)::uuid order by started_at desc limit 50);

-- name: SyncRuns :many
select id, trigger, scope, status, stats, error, started_at, finished_at from connector_sync_runs
where integration_id = $1 order by started_at desc limit 30;

-- name: ExtendLease :exec
update connector_sync_state set lease_until = now() + make_interval(mins => sqlc.arg(lease_minutes)) where integration_id = sqlc.arg(integration_id);
