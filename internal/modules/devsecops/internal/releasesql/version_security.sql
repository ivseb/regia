-- name: LatestSbomSummary :one
select format, components, received_at from sboms
where service_id = sqlc.arg(service_id)::uuid and lower(version) = lower(sqlc.arg(version)::text) order by received_at desc limit 1;

-- name: VersionArrivals :many
with run as (select distinct on (d.environment_id) d.environment_id, d.started_at, d.version, coalesce(nullif(d.digest, ''), r.digest, '') as digest, coalesce(r.commit, '') as sha
	from deployments_live d join environments e on e.id = d.environment_id and e.tenant_id = d.tenant_id
	left join releases r on r.tenant_id = d.tenant_id and r.id = d.release_id
	where d.service_id = sqlc.arg(service_id)::uuid and d.status = 'succeeded' and not e.ignored and not e.temporary
	order by d.environment_id, d.started_at desc, d.id desc)
select e.name, e.is_production, min(d.started_at) as arrived_at,
	case when true then (select r.release_id::text from release_arrivals r where r.service_id = sqlc.arg(service_id)::uuid and r.environment_id = e.id and r.version = sqlc.arg(version)::text
	 order by r.arrived_at limit 1) end as release_id,
	run.version as running_version, run.started_at as running_since, coalesce(run.digest, '')::text as running_digest, coalesce(run.sha, '')::text as running_commit, i.retired_at,
	(array_agg(c.number order by d.started_at desc) filter (where c.number is not null))[1] as change_number,
	(array_agg(d.approved_by order by d.started_at desc) filter (where d.approved_by is not null))[1] as approved_by, case when true then max(d.approved_at) end as approved_at
from deployments d
left join changes c on c.tenant_id = d.tenant_id and c.id = d.change_id
join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
left join run on run.environment_id = e.id
left join installations i on i.tenant_id = d.tenant_id and i.service_id = d.service_id and i.environment_id = d.environment_id
where d.service_id = sqlc.arg(service_id)::uuid and d.version = sqlc.arg(version)::text and d.status = 'succeeded'
	and (sqlc.arg(digest)::text = '' or coalesce(d.digest, '') = '' or d.digest = sqlc.arg(digest)::text)
group by e.id, e.name, e.is_production, e.ordinal, run.version, run.started_at, run.digest, run.sha, i.retired_at
order by e.ordinal, min(d.started_at), e.name;

-- name: VersionPromotionFindings :many
with rep as (
	select distinct on (scanner) id from vuln_reports where service_id = sqlc.arg(service_id)::uuid and lower(version) = lower(sqlc.arg(version)::text) order by scanner, scanned_at desc
)
select distinct f.cve, f.severity, coalesce(f.package, '')::text as package, coalesce(f.fixed_in, '')::text as fixed_in, f.kev
from rep join vuln_report_findings l on l.report_id = rep.id join findings f on f.id = l.finding_id
where f.severity <> 'info' and (f.stage in ('open', 'taken', 'in_progress', 'resolved') or (f.stage = 'closed' and f.closed_reason = 'auto'));

-- name: SbomComponentVersions :many
select c.name, coalesce(c.version, '')::text as version from sbom_components sc join components c on c.id = sc.component_id where sc.sbom_id = $1;
