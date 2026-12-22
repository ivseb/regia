-- L'ultima analisi del servizio, di una qualunque versione: serve a dire «analizzata un'altra versione».
-- name: EnvLastScans :many
select distinct on (r.service_id) r.service_id, r.version, r.scanned_at
from vuln_reports r where r.service_id = any(sqlc.arg(services)::uuid[]) and r.branch = ''
order by r.service_id, r.scanned_at desc;

-- name: EnvActive :many
select e.name, e.is_production from environments e
where not e.ignored and not e.temporary and exists (select 1 from deployments d where d.tenant_id = e.tenant_id and d.environment_id = e.id and d.service_id is not null
  and d.status in ('succeeded', 'running'))
order by e.ordinal, e.name;
