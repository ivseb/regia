-- name: Integrations :many
select i.id, i.name, i.active, i.config, i.secret_enc, i.created_at, i.updated_at,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null) as units_total,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'confirmed') as units_confirmed,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'suggested') as units_suggested,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'ignored') as units_ignored,
  (select count(*) from test_sets x where x.integration_id = i.id) as test_sets,
  (select count(*) from test_sets x where x.integration_id = i.id and x.change_number <> '') as test_sets_linked,
  (select count(*) from test_runs x where x.integration_id = i.id) as runs,
  (select count(*) from test_defects x where x.integration_id = i.id) as defects,
  st.next_run_at, coalesce(st.lease_until > now(), false)::bool as running, st.last_started_at, st.last_finished_at, st.last_status, st.last_error
from integrations i
left join connector_sync_state st on st.tenant_id = i.tenant_id and st.integration_id = i.id
where i.kind = 'alm' and (sqlc.narg(id)::uuid is null or i.id = sqlc.narg(id)::uuid)
order by lower(i.name), i.created_at;

-- name: CountIntegrations :one
select count(*) from integrations where kind = 'alm';

-- name: InsertIntegration :exec
insert into integrations (tenant_id, id, kind, name, config, secret_enc, active)
values (app_tenant(), sqlc.arg(id), 'alm', sqlc.arg(name), sqlc.arg(config), sqlc.arg(secret_enc), sqlc.arg(active));

-- name: InsertSyncState :exec
insert into connector_sync_state (tenant_id, integration_id) values (app_tenant(), $1);

-- name: UpdateIntegration :exec
update integrations set name = sqlc.arg(name), config = sqlc.arg(config), secret_enc = sqlc.arg(secret_enc), active = sqlc.arg(active), updated_at = now()
where id = sqlc.arg(id);

-- name: RescheduleSync :exec
update connector_sync_state set next_run_at = least(next_run_at, now() + make_interval(mins => sqlc.arg(interval_minutes))),
  cursors = case when sqlc.arg(reset_cursors) then '{}'::jsonb else cursors end where integration_id = sqlc.arg(integration_id);

-- name: ReopenDefects :exec
update test_defects set open = not (lower(status) = any(sqlc.arg(closed)::text[])), updated_at = now()
where integration_id = sqlc.arg(integration_id)::uuid;

-- name: ClearTesters :exec
update test_runs set tester = null where integration_id = sqlc.arg(integration_id)::uuid and tester is not null;

-- name: DeleteIntegration :one
delete from integrations where id = $1 and kind = 'alm' returning name;
