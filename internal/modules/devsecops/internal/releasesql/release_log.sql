-- name: ServiceCommitStats :one
select count(*)::int as commits, case when true then min(committed_at) end as oldest from service_commits where service_id = $1;

-- name: ReleaseCommitCount :one
select count(*)::int as total from service_commits where service_id = sqlc.arg(service_id)
	and (sqlc.narg(from_at)::pg_catalog.timestamptz is null or committed_at > sqlc.narg(from_at)::pg_catalog.timestamptz) and committed_at <= sqlc.arg(to_at)::pg_catalog.timestamptz;

-- name: ReleaseCommits :many
select sha, title, author, committed_at, url from service_commits where service_id = sqlc.arg(service_id)
	and (sqlc.narg(from_at)::pg_catalog.timestamptz is null or committed_at > sqlc.narg(from_at)::pg_catalog.timestamptz) and committed_at <= sqlc.arg(to_at)::pg_catalog.timestamptz
order by committed_at desc, sha limit sqlc.arg(max_rows)::bigint;

-- name: VulnReportCount :one
select count(*)::int as reports from vuln_reports where service_id = sqlc.arg(service_id)::uuid and lower(version) = lower(sqlc.arg(version)::text);

-- name: VersionOpenFindings :many
with rep as (
	select distinct on (r.scanner) r.id from vuln_reports r
	where r.service_id = sqlc.arg(service_id)::uuid and lower(r.version) = lower(sqlc.arg(version)::text)
	order by r.scanner, r.scanned_at desc
)
select distinct on (f.id) coalesce(f.cve, f.rule_ref, '')::text as cve, coalesce(f.package, '')::text as package, f.severity, coalesce(f.installed_version, '')::text as installed, coalesce(f.fixed_in, '')::text as fixed_in
from rep join vuln_report_findings l on l.report_id = rep.id
join findings f on f.id = l.finding_id and f.severity <> 'info'
	and (f.stage in ('open', 'taken', 'in_progress', 'resolved') or (f.stage = 'closed' and f.closed_reason = 'auto'));

-- name: LatestSbomID :one
select id::text from sboms where service_id = sqlc.arg(service_id)::uuid and lower(version) = lower(sqlc.arg(version)::text) order by received_at desc limit 1;

-- name: SbomPackages :many
select c.purl, c.name, coalesce(c.version, '')::text as version from sbom_components sc
join components c on c.tenant_id = sc.tenant_id and c.id = sc.component_id where sc.sbom_id = $1;

-- name: CabTasks :many
select m.id::text as meeting, b.name as body, m.scheduled_at, e.ref, e.title, i.purpose, coalesce(i.outcome, '')::text as outcome,
	coalesce((select v.version from cab_reviews v join changes c on c.id = v.change_id and c.tenant_id = v.tenant_id
		where v.meeting_id = m.id and c.element_id = e.id order by v.reviewed_at desc limit 1), '')::text as version
from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
join meeting_items i on i.tenant_id = m.tenant_id and i.meeting_id = m.id
join elements e on e.id = i.element_id and e.tenant_id = i.tenant_id and e.deleted_at is null
join element_types t on t.id = e.type_id and t.tenant_id = e.tenant_id and t.key = 'change'
where b.kind = any(sqlc.arg(kinds)::text[]) and m.status <> 'cancelled' and
	((sqlc.arg(ref)::text <> '' and e.ref = sqlc.arg(ref)::text) or (sqlc.arg(ref)::text = '' and i.outcome is null and m.status in ('planned', 'convened', 'held') and
	(b.chair_id::text = sqlc.arg(member_id)::text or b.secretary_id::text = sqlc.arg(member_id)::text or exists (select 1 from meeting_attendance ma where ma.meeting_id = m.id and ma.member_id::text = sqlc.arg(member_id)::text))))
order by m.scheduled_at desc, m.id, e.ref limit 200;

-- name: HandoffTickets :many
select distinct ticket from cve_handoffs where upper(change_ref) = any(sqlc.arg(refs)::text[]) and ticket <> '' order by ticket;

-- name: LastCabReview :one
select version, reviewed_at, sections from cab_reviews where change_id = sqlc.arg(change_id)::uuid and member_id::text = sqlc.arg(member_id)::text order by reviewed_at desc, id limit 1;

-- name: InsertCabReview :exec
insert into cab_reviews (tenant_id, change_id, member_id, meeting_id, version, sections)
values (app_tenant(), sqlc.arg(change_id)::uuid, sqlc.arg(member_id)::uuid, nullif(sqlc.arg(meeting)::text, '')::uuid, sqlc.arg(version)::text, sqlc.narg(sections)::jsonb);

-- name: IsCabMeeting :one
select exists (select 1 from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
	where m.id::text = sqlc.arg(id)::text and b.kind = any(sqlc.arg(kinds)::text[]) and not exists (
		select 1 from meeting_items i join elements e on e.tenant_id = i.tenant_id and e.id = i.element_id
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		where i.meeting_id = m.id and t.key not in ('change', 'change_model')));

-- name: IsCabBody :one
select exists (select 1 from governance_bodies where id::text = sqlc.arg(id)::text and kind = any(sqlc.arg(kinds)::text[]));

-- name: IsChangeSubject :one
select exists (select 1 from elements e join element_types t on t.id = e.type_id and t.tenant_id = e.tenant_id where e.id = sqlc.arg(element_id)::uuid and e.deleted_at is null and t.key in ('change', 'change_model'));
