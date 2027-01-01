-- name: ListIntegrations :many
select i.id, i.name, i.active, i.config, i.secret_enc, i.created_at, i.updated_at,
  p.name as profile_name, p.current_version as profile_version,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null) as repo_total,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'confirmed') as repo_confirmed,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'suggested') as repo_suggested,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'ignored') as repo_ignored,
  st.next_run_at, coalesce(st.lease_until > now(), false)::boolean as running, st.last_started_at, st.last_finished_at, st.last_status, st.last_error, st.rate_limit
from integrations i
left join pipeline_profiles p on p.tenant_id = i.tenant_id and p.id = nullif(i.config->>'profile_id', '')::uuid
left join connector_sync_state st on st.tenant_id = i.tenant_id and st.integration_id = i.id
where i.kind = 'github' and (sqlc.narg(id)::uuid is null or i.id = sqlc.narg(id)::uuid)
order by lower(i.name), i.created_at;

-- name: PipelineProfileExists :one
select exists (select 1 from pipeline_profiles where id = $1);

-- name: CountIntegrations :one
select count(*) from integrations where kind = 'github';

-- name: InsertIntegration :exec
insert into integrations (tenant_id, id, kind, name, config, secret_enc, active)
values (app_tenant(), $1, 'github', $2, $3, $4, $5);

-- name: InsertSyncState :exec
insert into connector_sync_state (tenant_id, integration_id) values (app_tenant(), $1);

-- name: UpdateIntegration :exec
update integrations set name = $2, config = $3, secret_enc = $4, active = $5, updated_at = now() where id = $1;

-- name: PullSyncForward :exec
update connector_sync_state set next_run_at = least(next_run_at, now() + make_interval(mins => sqlc.arg(minutes)::int))
where integration_id = $1;

-- name: DeleteIntegration :one
delete from integrations where id = $1 and kind = 'github' returning name;

-- name: UpdateIntegrationSecret :exec
update integrations set secret_enc = $2, updated_at = now() where id = $1;

-- name: ProbeRepository :one
select full_name, coalesce(default_branch, '')::text as default_branch from connector_repositories
where integration_id = $1 and mapping_status = 'confirmed' and missing_since is null
order by private desc, lower(full_name) limit 1;

-- name: ListRecentIntegrations :many
select i.id, i.name, i.active, i.config, i.secret_enc, i.created_at, i.updated_at,
  p.name as profile_name, p.current_version as profile_version,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null) as repo_total,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'confirmed') as repo_confirmed,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'suggested') as repo_suggested,
  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'ignored') as repo_ignored,
  st.next_run_at, coalesce(st.lease_until > now(), false)::boolean as running, st.last_started_at, st.last_finished_at, st.last_status, st.last_error, st.rate_limit
from integrations i
left join pipeline_profiles p on p.tenant_id = i.tenant_id and p.id = nullif(i.config->>'profile_id', '')::uuid
left join connector_sync_state st on st.tenant_id = i.tenant_id and st.integration_id = i.id
where i.kind = 'github'
order by i.created_at desc limit 50;


-- name: InsertPendingIntegration :exec
insert into integrations (tenant_id, id, kind, name, config, secret_enc, active)
values (app_tenant(), $1, 'github', $2, $3, $4, false);

-- name: SaveIntegrationConfig :exec
update integrations set config = $2, secret_enc = $3, active = coalesce(sqlc.narg(active)::boolean, active), updated_at = now() where id = $1;
