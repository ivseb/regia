-- name: ServiceControls :many
-- L'ultimo esito di ogni controllo automatico per servizio; nullo se non è mai arrivato.
select s.id::text as id, s.name, s.application_element_id::text as application_id,
  (select max(r.scanned_at) from vuln_reports r where r.tenant_id = s.tenant_id and r.service_id = s.id)::timestamptz as libraries_at,
  (select max(c.scanned_at) from code_scans c where c.tenant_id = s.tenant_id and c.service_id = s.id and c.category = 'code')::timestamptz as code_at,
  (select max(c.scanned_at) from code_scans c where c.tenant_id = s.tenant_id and c.service_id = s.id and c.category = 'secret')::timestamptz as secrets_at,
  (select max(c.scanned_at) from code_scans c where c.tenant_id = s.tenant_id and c.service_id = s.id and c.category = 'config')::timestamptz as config_at
from application_release_services s
where s.archived_at is null and s.application_element_id = any(sqlc.arg(ids)::uuid[]) order by s.name, s.id;

-- name: SecurityTests :many
-- L'ultima prova di sicurezza conclusa e ogni quanti mesi va rifatta, secondo la cadenza dell'organizzazione.
select a.element_id::text as application_id, min(c.months)::int as months,
  (select max(x.concluded_at) from ext_security_test x where x.tenant_id = a.tenant_id and a.element_id = any(x.application_ids)
    and x.stage = 'concluded' and x.kind in ('pentest', 'dast'))::timestamptz as last_at,
  exists (select 1 from ext_security_test x where x.tenant_id = a.tenant_id and a.element_id = any(x.application_ids)
    and x.stage in ('requested', 'preparing', 'planned', 'running') and x.kind in ('pentest', 'dast')) as booked
from ext_application a
join sectest_cadence c on c.tenant_id = a.tenant_id and c.criticality = a.criticality and c.months > 0 and c.kind in ('pentest', 'dast')
where a.element_id = any(sqlc.arg(ids)::uuid[]) group by a.tenant_id, a.element_id;

-- name: SilentSources :many
select i.id::text as id, i.name, i.kind, s.last_finished_at::timestamptz as last_at, coalesce(s.last_status, '')::text as status
from integrations i join connector_sync_state s on s.tenant_id = i.tenant_id and s.integration_id = i.id
where i.active and (s.last_status = 'error' or s.last_finished_at < sqlc.arg(before)::timestamptz) order by i.name;

-- name: LibraryUse :many
-- Dove si usa una libreria: l'ultimo inventario di ogni servizio.
select e.id::text as application_id, s.name as service, c.name as library, coalesce(c.version, '')::text as version, b.received_at
from application_release_services s
join elements e on e.tenant_id = s.tenant_id and e.id = s.application_element_id
join lateral (select b.id, b.received_at from sboms b where b.tenant_id = s.tenant_id and b.service_id = s.id order by b.received_at desc, b.id desc limit 1) b on true
join sbom_components sc on sc.tenant_id = s.tenant_id and sc.sbom_id = b.id
join components c on c.tenant_id = sc.tenant_id and c.id = sc.component_id
where s.archived_at is null and s.application_element_id = any(sqlc.arg(ids)::uuid[])
  and strpos(lower(c.name), lower(sqlc.arg(q)::text)) > 0 and (sqlc.arg(version)::text = '' or c.version = sqlc.arg(version)::text)
order by lower(e.title), s.name, c.name limit 500;

-- name: ApplicationsWithInventory :many
-- Le applicazioni di cui si conoscono i componenti di ogni parte: ne basta una senza elenco per non poter escludere niente.
select s.application_element_id::text as application_id,
  coalesce(array_agg(s.name order by s.name) filter (where not exists (select 1 from sboms b where b.tenant_id = s.tenant_id and b.service_id = s.id)), '{}')::text[] as unlisted
from application_release_services s
where s.archived_at is null and s.application_element_id = any(sqlc.arg(ids)::uuid[])
group by s.application_element_id;
