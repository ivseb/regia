-- name: ApplicationFacts :one
select a.criticality, a.rto_minutes, t.name as team from ext_application a
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id where a.element_id = sqlc.arg(application_id);

-- name: LastRelease :one
select r.version, sv.name as service, en.name as environment, en.is_production as production, r.arrived_at as at
from release_arrivals r join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
where sv.application_element_id = sqlc.arg(application_id) and r.arrived_at <= sqlc.arg(now)
order by en.is_production desc, r.arrived_at desc limit 1;

-- name: OpenFindingCounts :one
select count(*)::int as open, (count(*) filter (where due_at < sqlc.arg(now)))::int as overdue, (count(*) filter (where severity = 'critical'))::int as critical
from findings where application_element_id = sqlc.arg(application_id) and status = 'open' and stage in ('open', 'taken', 'in_progress');

-- name: ApplicationDocuments :many
select e.id::text as id, coalesce(e.ref, '') as key, e.title, t.key as type, t.name as type_name, coalesce(o.name, '') as state, coalesce(o.category, '') as state_cat,
	coalesce((select a.supports_critical_function from ext_application a where a.tenant_id = e.tenant_id and a.element_id = e.id), false)::bool as critical
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join relations r on r.tenant_id = e.tenant_id and r.source_id = e.id
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'documents'
where r.target_id = sqlc.arg(application_id) and e.deleted_at is null and t.key = 'page'
order by (lower(e.title) ~ 'runbook|ripristino|disaster|continuit|recovery') desc, e.title limit 100;

-- name: ApplicationDependents :many
select e.id::text as id, coalesce(e.ref, '') as key, e.title, t.key as type, t.name as type_name, coalesce(o.name, '') as state, coalesce(o.category, '') as state_cat,
	coalesce((select a.supports_critical_function from ext_application a where a.tenant_id = e.tenant_id and a.element_id = e.id), false)::bool as critical
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join relations r on r.tenant_id = e.tenant_id
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.ea_category = 'dependency' and rt.impact_direction <> 'none' and not rt.archived
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and t.key = 'application'
  and ((rt.impact_direction = 'forward' and r.target_id = sqlc.arg(application_id) and r.source_id = e.id)
    or (rt.impact_direction = 'reverse' and r.source_id = sqlc.arg(application_id) and r.target_id = e.id))
order by e.title limit 12;

-- name: ReleaseTimeline :many
select r.arrived_at as at, e.title, coalesce(e.ref, '')::text as ref, r.version, en.name as environment
from release_arrivals r join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
join elements e on e.tenant_id = sv.tenant_id and e.id = sv.application_element_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where sv.application_element_id = any(sqlc.arg(application_ids)::uuid[]) and en.is_production
  and r.arrived_at between sqlc.arg(from_at) and sqlc.arg(to_at) order by r.arrived_at;

-- name: FindingTimeline :many
select f.first_seen as at, coalesce(f.cve, f.rule_ref, '')::text as title, f.severity, e.title as application, coalesce(e.ref, '')::text as ref
from findings f join elements e on e.tenant_id = f.tenant_id and e.id = f.application_element_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where f.application_element_id = any(sqlc.arg(application_ids)::uuid[]) and f.severity in ('critical', 'high')
  and f.first_seen between sqlc.arg(from_at) and sqlc.arg(to_at) order by f.first_seen limit 12;
