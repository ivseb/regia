-- name: Integrations :many
-- Con id nullo elenca tutte le integrazioni Sonar, altrimenti legge quella indicata.
select i.id, i.name, i.active, i.config, i.secret_enc, i.created_at, i.updated_at,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null) as projects_total,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'confirmed') as projects_confirmed,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'suggested') as projects_suggested,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'ignored') as projects_ignored,
  (select count(*) from code_quality q where q.integration_id = i.id) as records_read,
  (select count(*) from code_quality q where q.integration_id = i.id and q.gate_status = 'error') as records_failing,
  st.next_run_at, (coalesce(st.lease_until > now(), false))::bool as running, st.last_started_at, st.last_finished_at, st.last_status, st.last_error
from integrations i
left join connector_sync_state st on st.tenant_id = i.tenant_id and st.integration_id = i.id
where i.kind = 'sonar' and (sqlc.narg(id)::uuid is null or i.id = sqlc.narg(id))
order by lower(i.name), i.created_at;

-- name: CountIntegrations :one
select count(*) from integrations where kind = 'sonar';

-- name: InsertIntegration :exec
insert into integrations (tenant_id, id, kind, name, config, secret_enc, active)
values (app_tenant(), sqlc.arg(id), 'sonar', sqlc.arg(name), sqlc.arg(config), sqlc.arg(secret_enc), sqlc.arg(active));

-- name: InsertSyncState :exec
insert into connector_sync_state (tenant_id, integration_id) values (app_tenant(), $1);

-- name: UpdateIntegration :exec
update integrations set name = sqlc.arg(name), config = sqlc.arg(config), secret_enc = sqlc.arg(secret_enc), active = sqlc.arg(active), updated_at = now()
where id = sqlc.arg(id);

-- name: BringSyncForward :exec
update connector_sync_state set next_run_at = least(next_run_at, now() + make_interval(mins => sqlc.arg(minutes)::int))
where integration_id = sqlc.arg(integration_id);

-- name: DeleteQualities :exec
delete from code_quality where integration_id = $1;

-- name: DeleteIntegration :one
delete from integrations where id = $1 and kind = 'sonar' returning name;
