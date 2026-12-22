-- name: CveInstallations :many
with installed as (
	select distinct on (d.service_id, d.environment_id) d.service_id, d.environment_id, e.name, e.ordinal, e.is_production,
			d.version, d.started_at, d.release_id
		from deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
		where d.service_id is not null and d.status in ('succeeded', 'running') and not e.ignored and not e.temporary
			and d.service_id = any(sqlc.arg(service_ids)::uuid[]) and d.status = 'succeeded'
		order by d.service_id, d.environment_id, d.started_at desc)
select i.service_id::uuid as service_id, i.name, i.is_production, i.version::text as version, i.started_at::pg_catalog.timestamptz as started_at,
	exists(select 1 from vuln_reports v where v.service_id = i.service_id) as has_source,
	case when true then r.scanner end as scanner, case when true then r.scanned_at end as scanned_at, case when true then r.received_at end as received_at,
	case when true then r.total end as total
from installed i left join lateral (
	select distinct on (v.scanner) v.scanner, v.scanned_at, v.received_at, v.total from vuln_reports v
	where v.service_id = i.service_id and lower(v.version) = lower(i.version)
	order by v.scanner, v.scanned_at desc, v.received_at desc, v.id desc
) r on true order by i.is_production desc, i.ordinal, i.name, i.service_id, r.scanner;

-- name: CriticalCases :many
with prod as (
	select distinct on (d.service_id, d.environment_id) d.service_id, d.environment_id, e.name, e.ordinal, e.is_production,
			d.version, d.started_at, d.release_id
		from deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
		where d.service_id is not null and d.status in ('succeeded', 'running') and not e.ignored and not e.temporary
			and d.service_id = any(sqlc.arg(service_ids)::uuid[]) and e.is_production and d.status = 'succeeded'
		order by d.service_id, d.environment_id, d.started_at desc),
	rep as (select distinct on (p.service_id, p.environment_id, r.scanner)
		p.service_id, p.environment_id, r.scanner, r.id, r.scanned_at
		from prod p left join vuln_reports r on r.service_id = p.service_id and lower(r.version) = lower(p.version)
		order by p.service_id, p.environment_id, r.scanner, r.scanned_at desc, r.received_at desc, r.id desc),
	selected as (select f.tenant_id, f.id, f.service_id, f.source, f.cve, coalesce(f.package, '') as pkg, f.stage, f.first_seen, f.due_at, f.closed_at,
		f.assignee_id, f.team_id, f.exception_id
		from findings f where f.service_id = any(sqlc.arg(service_ids)::uuid[]) and f.category = 'vulnerability' and f.severity = 'critical'
		and (f.stage in ('open','taken','in_progress','exception') or (f.stage in ('resolved','closed') and f.closed_at between sqlc.arg(closed_from)::pg_catalog.timestamptz and sqlc.arg(closed_to)::pg_catalog.timestamptz))
		order by (f.stage in ('closed','resolved')), f.first_seen, f.id)
select f.id, f.service_id::uuid as service_id, f.cve::text as cve, f.pkg::text as package, f.stage, f.first_seen, f.due_at, f.closed_at,
	m.display_name as assignee, t.name as team, case when true then to_char(x.until, 'YYYY-MM-DD') end as until,
	count(distinct r.environment_id) as production,
	count(distinct r.environment_id) filter (where r.scanner = f.source and r.scanned_at between sqlc.arg(fresh_from)::pg_catalog.timestamptz and sqlc.arg(closed_to)::pg_catalog.timestamptz) as evidence,
	count(distinct r.environment_id) filter (where l.finding_id is not null) as exposed
from selected f left join rep r on r.service_id = f.service_id
left join vuln_report_findings l on l.report_id = r.id and l.finding_id = f.id
left join members m on m.tenant_id = f.tenant_id and m.id = f.assignee_id left join org_units t on t.tenant_id = f.tenant_id and t.id = f.team_id
left join vuln_exceptions x on x.tenant_id = f.tenant_id and x.id = f.exception_id
group by f.id, f.service_id, f.cve, f.pkg, f.stage, f.first_seen, f.due_at, f.closed_at, m.display_name, t.name, x.until
order by (f.stage in ('closed','resolved')), f.first_seen, f.id;

-- name: ReleaseExecutors :many
select k.ord, coalesce(p.environment, '')::text as environment, m.display_name as executor, coalesce(b.display_name, '')::text as substitute
from unnest(sqlc.arg(service_ids)::uuid[], sqlc.arg(versions)::text[]) with ordinality as k(sid, version, ord)
join release_plans p on p.service_id = k.sid and lower(p.version) = lower(k.version) and p.status = 'planned'
join release_duties d on d.plan_id = p.id and d.tenant_id = p.tenant_id and d.duty = 'executor'
join members m on m.id = d.member_id and m.tenant_id = d.tenant_id
left join members b on b.id = d.substitute_id and b.tenant_id = d.tenant_id
order by k.ord, p.planned_for, p.id;

-- name: ClosingDeployment :one
select d.version::text as version, coalesce(ce.ref, c.number, '')::text as change_ref
from deployments_live d
join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
left join changes c on c.tenant_id = d.tenant_id and c.id = d.change_id
left join elements ce on ce.tenant_id = c.tenant_id and ce.id = c.element_id
where d.service_id = sqlc.arg(service_id)::uuid and e.is_production and d.status = 'succeeded' and d.started_at <= sqlc.arg(at)::pg_catalog.timestamptz
order by d.started_at desc limit 1;
