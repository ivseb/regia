-- name: VersionCoverage :many
with want as (select * from unnest(sqlc.arg(service_ids)::uuid[], sqlc.arg(versions)::text[]) as w(sid, v)),
	rep as (select distinct on (w.sid, w.v, r.scanner) w.sid, w.v, r.id, r.scanner from want w join vuln_reports r on r.service_id = w.sid and lower(r.version) = w.v
		order by w.sid, w.v, r.scanner, r.scanned_at desc, r.received_at desc, r.id desc)
select (rep.sid::text || '|' || rep.v)::text as key, (array_agg(distinct f.cve || '|' || lower(coalesce(f.package, ''))) filter (where f.cve is not null))::text[] as findings,
	(array_agg(distinct rep.scanner))::text[] as scanners
from rep left join vuln_report_findings l on l.report_id = rep.id left join findings f on f.id = l.finding_id group by 1;

-- name: ActiveStatementDays :many
select ('VEX-' || number)::text as code, to_char(until, 'YYYY-MM-DD')::text as day from vuln_statements where revoked_at is null;

-- name: FindingPhaseInstants :one
select f.first_seen, f.stage, f.taken_at, f.closed_at,
	case when true then (select min(e.at) from vuln_events e where e.tenant_id = f.tenant_id and e.finding_id = f.id and e.actor_id is not null) end as human_at,
	case when true then (select min(e.at) from vuln_events e where e.tenant_id = f.tenant_id and e.finding_id = f.id and e.to_stage = 'resolved') end as resolved_at,
	case when true then (select max(e.at) from vuln_events e where e.tenant_id = f.tenant_id and e.finding_id = f.id and e.kind = 'closed_auto') end as closed_auto_at,
	(coalesce((select sum(extract(epoch from (coalesce(x2.decided_at, sqlc.arg(now)::pg_catalog.timestamptz) - x2.requested_at)))
	  from vuln_exception_findings xf join vuln_exceptions x2 on x2.tenant_id = xf.tenant_id and x2.id = xf.exception_id
	  where xf.tenant_id = f.tenant_id and xf.finding_id = f.id), 0)::float8
	+ coalesce((select sum(extract(epoch from (coalesce(fa.approval_decided_at, sqlc.arg(now)::pg_catalog.timestamptz) - fa.approval_asked_at)))
	  from fix_attempt_findings ff join fix_attempts fa on fa.tenant_id = ff.tenant_id and fa.id = ff.attempt_id
	  where ff.tenant_id = f.tenant_id and ff.finding_id = f.id and fa.approval_asked_at is not null), 0)::float8)::float8 as approval_secs,
	(exists (select 1 from vuln_exception_findings xf join vuln_exceptions x2 on x2.tenant_id = xf.tenant_id and x2.id = xf.exception_id
	  where xf.tenant_id = f.tenant_id and xf.finding_id = f.id and x2.status = 'pending')
	or exists (select 1 from fix_attempt_findings ff join fix_attempts fa on fa.tenant_id = ff.tenant_id and fa.id = ff.attempt_id
	  where ff.tenant_id = f.tenant_id and ff.finding_id = f.id and fa.approval_asked_at is not null and fa.approval_decided_at is null
	    and fa.status not in ('failed','abandoned','withdrawn')))::bool as pending
from findings f where f.id::text = sqlc.arg(id)::text;
