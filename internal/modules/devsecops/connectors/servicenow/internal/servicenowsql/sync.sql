-- name: IntegrationActive :one
select active from integrations where id = $1 and kind = 'servicenow';

-- name: ClaimSync :execrows
insert into connector_sync_state (tenant_id, integration_id, lease_until, last_started_at, last_status)
values (app_tenant(), sqlc.arg(integration_id), now() + make_interval(mins => sqlc.arg(minutes)::int), now(), 'running')
on conflict (tenant_id, integration_id) do update set lease_until = excluded.lease_until, last_started_at = now(), last_status = 'running'
where connector_sync_state.lease_until is null or connector_sync_state.lease_until < now();

-- name: InsertSyncRun :exec
insert into connector_sync_runs (tenant_id, id, integration_id, trigger, scope, status)
values (app_tenant(), sqlc.arg(id), sqlc.arg(integration_id), sqlc.arg(trigger), sqlc.arg(scope), 'running');

-- name: DueIntegrations :many
select i.tenant_id::text as tenant_id, i.id::text as id from integrations i
left join connector_sync_state st on st.tenant_id = i.tenant_id and st.integration_id = i.id
where i.kind = 'servicenow' and i.active
  and (st.next_run_at is null or st.next_run_at <= now())
  and (st.lease_until is null or st.lease_until < now())
order by st.next_run_at nulls first limit 20;

-- name: BringSyncNow :exec
update connector_sync_state set next_run_at = now() where integration_id = $1;

-- name: SyncInterval :one
select coalesce((config->>'interval_minutes')::int, 30)::int from integrations where id = $1;

-- name: FinishSyncState :exec
update connector_sync_state set lease_until = null, last_finished_at = now(), last_status = sqlc.arg(status), last_error = sqlc.arg(last_error),
  next_run_at = case when sqlc.arg(keep_next)::bool then next_run_at else sqlc.arg(next_run_at)::timestamptz end
where integration_id = sqlc.arg(integration_id);

-- name: FinishSyncRun :exec
update connector_sync_runs set status = sqlc.arg(status), stats = sqlc.arg(stats), error = sqlc.arg(error), finished_at = now() where id = sqlc.arg(id);

-- name: PruneSyncRuns :exec
delete from connector_sync_runs where integration_id = sqlc.arg(integration_id) and id not in (
  select id from connector_sync_runs where integration_id = sqlc.arg(integration_id) order by started_at desc limit 50);

-- name: SyncRuns :many
select id, trigger, scope, status, stats, error, started_at, finished_at from connector_sync_runs
where integration_id = $1 order by started_at desc limit 30;

-- name: InsertDelivery :execrows
insert into inbound_deliveries (tenant_id, integration_id, delivery_id) values (app_tenant(), sqlc.arg(integration_id), sqlc.arg(delivery_id))
on conflict do nothing;

-- name: UpsertIncident :one
insert into servicenow_incidents (tenant_id, id, integration_id, sys_id, number, priority, state, opened_at, resolved_at, closed_at,
  short_description, ci_sys_id, service_sys_id, url, repository_id, application_element_id, sys_updated_on)
values (app_tenant(), sqlc.arg(id), sqlc.arg(integration_id), sqlc.arg(sys_id), sqlc.arg(number), sqlc.arg(priority), sqlc.arg(state), sqlc.arg(opened_at),
  sqlc.narg(resolved_at), sqlc.narg(closed_at), sqlc.arg(short_description), sqlc.arg(ci_sys_id), sqlc.arg(service_sys_id), sqlc.arg(url),
  sqlc.narg(repository_id), sqlc.narg(application_element_id), sqlc.arg(sys_updated_on))
on conflict (tenant_id, integration_id, sys_id) do update set number = excluded.number, priority = excluded.priority,
  state = excluded.state, opened_at = excluded.opened_at, resolved_at = excluded.resolved_at, closed_at = excluded.closed_at,
  short_description = excluded.short_description, ci_sys_id = excluded.ci_sys_id, service_sys_id = excluded.service_sys_id,
  url = excluded.url, repository_id = excluded.repository_id, application_element_id = excluded.application_element_id,
  sys_updated_on = excluded.sys_updated_on, updated_at = now()
returning (xmax = 0) as inserted;

-- name: UpsertChange :one
insert into servicenow_changes (tenant_id, id, integration_id, sys_id, number, state, approval, type, planned_start, planned_end,
  actual_start, actual_end, short_description, ci_sys_id, service_sys_id, url, repository_id, application_element_id, sys_updated_on)
values (app_tenant(), sqlc.arg(id), sqlc.arg(integration_id), sqlc.arg(sys_id), sqlc.arg(number), sqlc.arg(state), sqlc.arg(approval), sqlc.arg(type),
  sqlc.narg(planned_start), sqlc.narg(planned_end), sqlc.narg(actual_start), sqlc.narg(actual_end), sqlc.arg(short_description), sqlc.arg(ci_sys_id),
  sqlc.arg(service_sys_id), sqlc.arg(url), sqlc.narg(repository_id), sqlc.narg(application_element_id), sqlc.arg(sys_updated_on))
on conflict (tenant_id, integration_id, sys_id) do update set number = excluded.number, state = excluded.state,
  approval = excluded.approval, type = excluded.type, planned_start = excluded.planned_start, planned_end = excluded.planned_end,
  actual_start = excluded.actual_start, actual_end = excluded.actual_end, short_description = excluded.short_description,
  ci_sys_id = excluded.ci_sys_id, service_sys_id = excluded.service_sys_id, url = excluded.url,
  repository_id = coalesce(excluded.repository_id, servicenow_changes.repository_id),
  application_element_id = coalesce(excluded.application_element_id, servicenow_changes.application_element_id),
  sys_updated_on = excluded.sys_updated_on, updated_at = now()
returning (xmax = 0) as inserted;

-- name: KnownChangeNumbers :many
select x.n::text as number from (
  select distinct on (n) n, c.updated_at from changes c, unnest(array_prepend(c.number, c.aliases)) n
  where c.updated_at > now() - interval '180 days' order by n, c.updated_at desc) x
where x.n ~ '^[A-Z]{2,10}[0-9]{4,12}$'
  and not exists (select 1 from servicenow_changes sc where sc.integration_id = sqlc.arg(integration_id) and upper(sc.number) = x.n and sc.state in ('3', '4', '7'))
order by x.updated_at desc limit sqlc.arg(row_limit)::int;
