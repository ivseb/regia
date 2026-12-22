-- name: ElementByRef :one
select e.id::text as id, e.ref::text as key, e.title, t.key as type_key from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
  and e.number is not null and e.id = (select element_ref_id(sqlc.arg(ref)::text));

-- name: ElementByID :one
select e.id::text as id, e.ref::text as key, e.title, t.key as type_key from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
  and e.id = sqlc.arg(id)::uuid;

-- name: ApplicationRefs :many
select e.id::text as id, e.ref::text as key, e.title as name, a.code, a.criticality, a.supports_critical_function as critical_function, t.name as team
from elements e join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
where e.id = any(sqlc.arg(ids)::uuid[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) order by e.title;

-- name: AssetApplicationIDs :many
select r.target_id::text from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = any(sqlc.arg(relation_keys)::text[])
where r.source_id = sqlc.arg(asset_id);

-- name: ServiceEnvironments :many
select e.id::text as id, e.name, e.is_production, e.ordinal from environments e
where exists (select 1 from deployments_live d where d.tenant_id = e.tenant_id and d.environment_id = e.id and d.service_id = any(sqlc.arg(service_ids)::uuid[]))
order by e.ordinal, e.name;

-- name: ServiceEnvironmentCells :many
select x.service_id::text as service_id, e.name, case when ok.started_at is null then null else ok.version end as version, case when ok.started_at is null then null else ok.started_at end as ok_at, x.status, x.started_at as last_at from (
  select distinct on (d.service_id, d.environment_id) d.service_id, d.environment_id, d.status, d.started_at
  from deployments_live d where d.service_id = any(sqlc.arg(service_ids)::uuid[]) order by d.service_id, d.environment_id, d.started_at desc) x
join environments e on e.tenant_id = app_tenant() and e.id = x.environment_id
left join lateral (select d.version, d.started_at from deployments_live d where d.service_id = x.service_id and d.environment_id = x.environment_id
  and d.status in ('succeeded', 'running') order by d.started_at desc limit 1) ok on true;

-- name: ServiceMapping :one
select declared_application, mapping_source from services where id = sqlc.arg(id);

-- name: AssetsWithApplications :many
select e.id::text as id, e.ref::text as key, e.title as name,
  coalesce(array_agg(r.target_id::text) filter (where r.target_id is not null), '{}')::text[] as applications,
  coalesce(bool_or(a.supports_critical_function), false)::bool as dora
from elements e join ext_logical_asset x on x.tenant_id = e.tenant_id and x.element_id = e.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join relation_types rt on rt.tenant_id = e.tenant_id and rt.key = any(sqlc.arg(relation_keys)::text[])
left join relations r on r.tenant_id = e.tenant_id and r.source_id = e.id and r.type_id = rt.id
left join ext_application a on a.tenant_id = r.tenant_id and a.element_id = r.target_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) group by 1, 2, 3 order by e.title;

-- name: LiveServiceIDs :many
select id::text from services where archived_at is null;

-- name: CriticalInProductionIDs :many
with cur as (select * from unnest(sqlc.arg(service_ids)::uuid[], sqlc.arg(versions)::text[]) c(sid, v)),
rep as (
  select distinct on (r.service_id, r.scanner) r.id from vuln_reports r join cur on cur.sid = r.service_id and lower(r.version) = lower(cur.v)
  order by r.service_id, r.scanner, r.scanned_at desc
)
select distinct f.id::text from rep join vuln_report_findings l on l.tenant_id = app_tenant() and l.report_id = rep.id
join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id and f.severity = 'critical'
  and f.status not in ('accepted', 'false_positive') and f.stage = any(sqlc.arg(open_stages)::text[]);

-- name: CriticalInProduction :many
with cur as (select * from unnest(sqlc.arg(service_ids)::uuid[], sqlc.arg(versions)::text[]) c(sid, v)),
rep as (
  select distinct on (r.service_id, r.scanner) r.id, r.service_id, cur.v
  from vuln_reports r join cur on cur.sid = r.service_id and lower(r.version) = lower(cur.v)
  order by r.service_id, r.scanner, r.scanned_at desc
)
select distinct on (f.id) f.cve::text as cve, f.severity, f.package, f.installed_version as version, f.fixed_in, f.layer, f.url, f.first_seen,
       sv.id::text as service_id, sv.name as service, rep.v::text as prod_version, sv.application_element_id as application_id, ae.ref as application_key, ae.title as application, a.criticality,
       coalesce(a.supports_critical_function, false)::bool as critical_function
from rep join vuln_report_findings l on l.tenant_id = app_tenant() and l.report_id = rep.id
join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id and f.severity = 'critical' and f.status not in ('accepted', 'false_positive') and f.stage = any(sqlc.arg(open_stages)::text[])
join services sv on sv.tenant_id = f.tenant_id and sv.id = rep.service_id and sv.archived_at is null
left join elements ae on ae.tenant_id = sv.tenant_id and ae.id = sv.application_element_id
left join spaces sp on sp.tenant_id = ae.tenant_id and sp.id = ae.space_id
left join ext_application a on a.tenant_id = ae.tenant_id and a.element_id = ae.id
order by f.id limit 2000;
