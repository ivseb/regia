-- name: Integrations :many
-- Con id nullo elenca tutte le integrazioni ServiceNow, altrimenti legge quella indicata. Il conteggio «da decidere»
-- usa la stessa condizione delle proposte di incidente (proposable in records.go).
select i.id, i.name, i.active, i.config, i.secret_enc, i.created_at, i.updated_at,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null) as services_total,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'confirmed') as services_confirmed,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'suggested') as services_suggested,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'ignored') as services_ignored,
  (select count(*) from servicenow_incidents x where x.integration_id = i.id) as records_incidents,
  (select count(*) from servicenow_incidents x where x.integration_id = i.id and x.dora_status = 'pending' and i.active and x.regia_incident_element_id is null and x.state <> '8' and x.application_element_id is not null) as records_pending,
  (select count(*) from servicenow_incidents x where x.integration_id = i.id and x.dora_status = 'pending' and not i.active and x.regia_incident_element_id is null and x.state <> '8' and x.application_element_id is not null) as records_held,
  (select count(*) from servicenow_changes x where x.integration_id = i.id) as records_changes,
  st.next_run_at, (coalesce(st.lease_until > now(), false))::bool as running, st.last_started_at, st.last_finished_at, st.last_status, st.last_error
from integrations i
left join connector_sync_state st on st.tenant_id = i.tenant_id and st.integration_id = i.id
where i.kind = 'servicenow' and (sqlc.narg(id)::uuid is null or i.id = sqlc.narg(id))
order by lower(i.name), i.created_at;

-- name: CountIntegrations :one
select count(*) from integrations where kind = 'servicenow';

-- name: InsertIntegration :exec
insert into integrations (tenant_id, id, kind, name, config, secret_enc, active)
values (app_tenant(), sqlc.arg(id), 'servicenow', sqlc.arg(name), sqlc.arg(config), sqlc.arg(secret_enc), sqlc.arg(active));

-- name: InsertSyncState :exec
insert into connector_sync_state (tenant_id, integration_id) values (app_tenant(), $1);

-- name: UpdateIntegration :exec
update integrations set name = sqlc.arg(name), config = sqlc.arg(config), secret_enc = sqlc.arg(secret_enc), active = sqlc.arg(active), updated_at = now()
where id = sqlc.arg(id);

-- name: BringSyncForward :exec
update connector_sync_state set next_run_at = least(next_run_at, now() + make_interval(mins => sqlc.arg(minutes)::int))
where integration_id = sqlc.arg(integration_id);

-- name: DeleteIntegration :one
delete from integrations where id = $1 and kind = 'servicenow' returning name;

-- name: SetIntegrationSecret :exec
update integrations set secret_enc = sqlc.arg(secret_enc), updated_at = now() where id = sqlc.arg(id);

-- name: IntegrationTenant :one
select case when true then connector_integration_tenant(sqlc.arg(id), 'servicenow') end as tenant_id;
