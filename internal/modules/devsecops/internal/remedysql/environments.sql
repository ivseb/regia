-- name: InstallationHealth :many
select (service_id::text || '|' || environment_id::text)::text as key, health from installations where retired_at is null and health <> '';

-- name: TemporaryEnvironments :many
select distinct on (e.id, d.service_id) e.id, e.name, d.service_id::uuid as service_id, d.version::text as version, e.branch, d.started_at::pg_catalog.timestamptz as started_at, e.expires_at,
	coalesce((select b.state from branches b where b.service_id = d.service_id and b.ref = e.branch), '')::text as branch_state
from environments e join deployments_live d on d.tenant_id = e.tenant_id and d.environment_id = e.id
where e.temporary and d.service_id = any(sqlc.arg(service_ids)::uuid[]) and d.status in ('succeeded', 'running')
order by e.id, d.service_id, d.started_at desc;
