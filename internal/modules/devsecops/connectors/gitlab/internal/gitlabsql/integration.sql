-- name: Integrations :many
-- Con id nullo elenca tutte le integrazioni GitLab, altrimenti legge quella indicata.
select i.id, i.name, i.active, i.config, i.secret_enc, i.created_at, i.updated_at,
  p.name as profile_name, p.current_version as profile_version,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null) as projects_total,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'confirmed') as projects_confirmed,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'suggested') as projects_suggested,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'ignored') as projects_ignored,
  st.next_run_at, (coalesce(st.lease_until > now(), false))::bool as running, st.last_started_at, st.last_finished_at, st.last_status, st.last_error, st.rate_limit
from integrations i
left join pipeline_profiles p on p.tenant_id = i.tenant_id and p.id = nullif(i.config->>'profile_id', '')::uuid
left join connector_sync_state st on st.tenant_id = i.tenant_id and st.integration_id = i.id
where i.kind = 'gitlab' and (sqlc.narg(id)::uuid is null or i.id = sqlc.narg(id))
order by lower(i.name), i.created_at;

-- name: ProfileExists :one
select exists (select 1 from pipeline_profiles where id = $1);

-- name: CountIntegrations :one
select count(*) from integrations where kind = 'gitlab';

-- name: InsertIntegration :exec
insert into integrations (tenant_id, id, kind, name, config, secret_enc, active)
values (app_tenant(), sqlc.arg(id), 'gitlab', sqlc.arg(name), sqlc.arg(config), sqlc.arg(secret_enc), sqlc.arg(active));

-- name: InsertSyncState :exec
insert into connector_sync_state (tenant_id, integration_id) values (app_tenant(), $1);

-- name: UpdateIntegration :exec
update integrations set name = sqlc.arg(name), config = sqlc.arg(config), secret_enc = sqlc.arg(secret_enc), active = sqlc.arg(active), updated_at = now()
where id = sqlc.arg(id);

-- name: BringSyncForward :exec
update connector_sync_state set next_run_at = least(next_run_at, now() + make_interval(mins => sqlc.arg(minutes)::int))
where integration_id = sqlc.arg(integration_id);

-- name: DeleteIntegration :one
delete from integrations where id = $1 and kind = 'gitlab' returning name;

-- name: SetIntegrationSecret :exec
update integrations set secret_enc = sqlc.arg(secret_enc), updated_at = now() where id = sqlc.arg(id);

-- name: ProfileVersionDefinition :one
select p.name, p.current_version, v.definition from pipeline_profiles p
join pipeline_profile_versions v on v.tenant_id = p.tenant_id and v.profile_id = p.id and v.version = p.current_version
where p.id = $1;

-- name: ProfileDefinition :one
select v.definition, v.version from pipeline_profiles p
join pipeline_profile_versions v on v.tenant_id = p.tenant_id and v.profile_id = p.id and v.version = p.current_version
where p.id = $1;

-- name: IntegrationIsActive :one
select active from integrations where id = $1;

-- name: IntegrationTenant :one
select case when true then connector_integration_tenant(sqlc.arg(id), 'gitlab') end as tenant_id;
