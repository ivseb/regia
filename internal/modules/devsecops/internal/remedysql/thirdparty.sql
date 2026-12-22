-- name: ApplicationServices :many
select id, name from services where application_element_id = sqlc.arg(application_id)::uuid and archived_at is null order by lower(name);

-- name: ServicesRunning :many
select run.service_id::uuid as service_id, run.name, run.is_production, run.version::text as version, run.started_at::pg_catalog.timestamptz as started_at
from (
	select distinct on (d.service_id, d.environment_id) d.service_id, d.environment_id, e.name, e.ordinal, e.is_production,
			d.version, d.started_at, d.release_id
		from deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
		where d.service_id is not null and d.status in ('succeeded', 'running') and not e.ignored and not e.temporary and d.service_id = any(sqlc.arg(service_ids)::uuid[])
		order by d.service_id, d.environment_id, d.started_at desc) run
order by run.ordinal, run.name;

-- name: ServicesLastAnalysis :many
select er.service_id::uuid as service_id, max(er.scanned_at)::pg_catalog.timestamptz as analyzed_at from (
	select distinct on (run.service_id, run.environment_id, r.scanner) r.id as report_id, r.scanned_at, run.service_id,
			run.environment_id, run.name, run.ordinal, run.is_production, run.version
		from (
			select distinct on (d.service_id, d.environment_id) d.service_id, d.environment_id, e.name, e.ordinal, e.is_production,
					d.version, d.started_at, d.release_id
				from deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
				where d.service_id is not null and d.status in ('succeeded', 'running') and not e.ignored and not e.temporary and d.service_id = any(sqlc.arg(service_ids)::uuid[])
				order by d.service_id, d.environment_id, d.started_at desc) run
		join vuln_reports r on r.service_id = run.service_id and lower(r.version) = lower(run.version)
		order by run.service_id, run.environment_id, r.scanner, r.scanned_at desc, r.received_at desc, r.id desc) er group by 1;
