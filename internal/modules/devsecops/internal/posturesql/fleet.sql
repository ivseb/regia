-- name: RunningVersions :many
-- Che cosa gira in ogni ambiente di ogni applicazione, e quante sue parti hanno un controllo proprio di quella versione.
select s.application_element_id::text as application_id, e.name as environment, e.is_production, e.ordinal,
  count(*)::int as services,
  count(*) filter (where exists (select 1 from vuln_reports r where r.tenant_id = i.tenant_id and r.service_id = i.service_id and lower(r.version) = lower(d.version)))::int as checked,
  array_agg(distinct d.version order by d.version)::text[] as versions
from installations i
join services s on s.tenant_id = i.tenant_id and s.id = i.service_id and s.archived_at is null
join environments e on e.tenant_id = i.tenant_id and e.id = i.environment_id and not e.ignored and not e.temporary
join lateral (select d.version from deployments d where d.tenant_id = i.tenant_id and d.service_id = i.service_id and d.environment_id = i.environment_id
  and d.status in ('succeeded', 'running') order by d.started_at desc, d.id desc limit 1) d on true
where i.retired_at is null and s.application_element_id = any(sqlc.arg(ids)::uuid[])
group by s.application_element_id, e.name, e.is_production, e.ordinal
order by 1, e.is_production desc, e.ordinal desc, e.name;

-- name: ProblemsRunning :many
-- In quali ambienti gira ogni problema grave: conta l'ultimo controllo della versione che c'è adesso. Un problema chiuso
-- perché la produzione è aggiornata può girare ancora altrove: closed lo dice. internet: uno di quegli ambienti è aperto a Internet.
-- Ciò che non viene dal controllo di una versione (una prova di sicurezza, il codice) sta dove il servizio è in produzione.
with rep as materialized (
  select distinct on (i.service_id, i.environment_id, r.scanner) r.id, r.scanned_at, s.application_element_id, e.name as environment, i.exposure
  from installations i
  join services s on s.tenant_id = i.tenant_id and s.id = i.service_id and s.archived_at is null and s.application_element_id = any(sqlc.arg(ids)::uuid[])
  join environments e on e.tenant_id = i.tenant_id and e.id = i.environment_id and not e.ignored and not e.temporary
  join lateral (select d.version from deployments d where d.tenant_id = i.tenant_id and d.service_id = i.service_id and d.environment_id = i.environment_id
    and d.status in ('succeeded', 'running') order by d.started_at desc, d.id desc limit 1) d on true
  join vuln_reports r on r.tenant_id = i.tenant_id and r.service_id = i.service_id and lower(r.version) = lower(d.version)
  where i.retired_at is null
  order by i.service_id, i.environment_id, r.scanner, r.scanned_at desc, r.received_at desc, r.id desc
), placed as (
  select rep.application_element_id, rep.environment, rep.exposure, l.finding_id, false as loose, rep.scanned_at from rep join vuln_report_findings l on l.report_id = rep.id
  union all
  select f.application_element_id, e.name, i.exposure, f.id, true, null::timestamptz
  from findings f
  join installations i on i.tenant_id = f.tenant_id and i.service_id = f.service_id and i.retired_at is null
  join environments e on e.tenant_id = i.tenant_id and e.id = i.environment_id and e.is_production and not e.ignored and not e.temporary
  where f.stage in ('open', 'taken', 'in_progress') and (f.kev or f.severity = 'critical' or f.validity = 'valid') and f.application_element_id = any(sqlc.arg(ids)::uuid[])
    and not exists (select 1 from vuln_report_findings l where l.tenant_id = f.tenant_id and l.finding_id = f.id)
)
select p.application_element_id::text as application_id, coalesce(nullif(f.cve, ''), f.rule_ref, f.id::text)::text as cve,
  array_agg(distinct p.environment order by p.environment)::text[] as environments, bool_or(p.exposure = 'internet')::boolean as internet,
  bool_and(f.stage in ('closed', 'resolved'))::boolean as closed, bool_and(p.loose)::boolean as loose, bool_or(f.kev)::boolean as kev,
  coalesce(max(f.package) filter (where f.category = 'vulnerability'), '')::text as package, coalesce(max(f.summary), max(f.package), '')::text as summary, coalesce(max(f.fixed_in), '')::text as fixed_in,
  max(p.scanned_at)::timestamptz as scanned_at
from placed p
join findings f on f.id = p.finding_id and (f.kev or f.severity = 'critical' or f.validity = 'valid')
  and (f.stage in ('open', 'taken', 'in_progress', 'resolved') or (f.stage = 'closed' and f.closed_reason = 'auto'))
group by p.application_element_id, coalesce(nullif(f.cve, ''), f.rule_ref, f.id::text)
order by 1, 2;

-- name: PipelineSignals :many
-- L'ultima volta che si è saputo qualcosa di ogni applicazione dalle sue pipeline: un controllo, un'esecuzione, un lavoro su un ramo.
select s.application_element_id::text as application_id, count(*)::int as services,
  max(greatest(v.at, c.at))::timestamptz as checked_at, max(b.at)::timestamptz as built_at, max(w.at)::timestamptz as worked_at
from services s
left join lateral (select max(r.scanned_at) as at from vuln_reports r where r.tenant_id = s.tenant_id and r.service_id = s.id) v on true
left join lateral (select max(r.scanned_at) as at from code_scans r where r.tenant_id = s.tenant_id and r.service_id = s.id) c on true
left join lateral (select max(r.at) as at from check_runs r where r.tenant_id = s.tenant_id and r.service_id = s.id) b on true
left join lateral (select max(r.last_at) as at from branches r where r.tenant_id = s.tenant_id and r.service_id = s.id) w on true
where s.archived_at is null and s.application_element_id = any(sqlc.arg(ids)::uuid[])
group by s.application_element_id;

-- name: ApplicationAssets :many
-- Gli asset logici di cui fa parte, o da cui è usata, ogni applicazione. Li tiene Architettura: qui si leggono soltanto.
select distinct r.target_id::text as application_id, e.id::text as id, e.ref::text as key, e.title
from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key in ('composed_of', 'uses')
join ext_logical_asset x on x.tenant_id = r.tenant_id and x.element_id = r.source_id
join elements e on e.tenant_id = r.tenant_id and e.id = r.source_id and e.deleted_at is null
  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
where r.target_id = any(sqlc.arg(ids)::uuid[])
order by 1, e.title, 2;
