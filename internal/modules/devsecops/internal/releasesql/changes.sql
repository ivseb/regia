-- name: ApplicationActiveServices :many
select id::text, name from application_release_services where archived_at is null and application_element_id = sqlc.arg(application_id)::uuid order by name;

-- name: LatestReleaseOfVersion :one
select id::text from releases where service_id = sqlc.arg(service_id)::uuid and lower(version) = lower(sqlc.arg(version)::text) order by released_at desc limit 1;

-- name: LastProductionAt :one
select case when true then max(x.at) end as last_at from (
	select d.started_at as at from deployments d
	join environments en on en.tenant_id = d.tenant_id and en.id = d.environment_id and en.is_production
	where d.service_id = sqlc.arg(service_id)::uuid and d.status = 'succeeded'
	union all
	select r.released_at from releases r
	join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id and en.is_production
	where r.service_id = sqlc.arg(service_id)::uuid) x;

-- name: WindowCommitCount :one
select count(distinct sha) as commits from element_commits where service_id = sqlc.arg(service_id)::uuid
	and (sqlc.narg(from_at)::pg_catalog.timestamptz is null or committed_at > sqlc.narg(from_at)::pg_catalog.timestamptz) and committed_at <= sqlc.arg(to_at)::pg_catalog.timestamptz;

-- name: WindowElementIDs :many
select distinct element_id::text from element_commits where service_id = sqlc.arg(service_id)::uuid
	and (sqlc.narg(from_at)::pg_catalog.timestamptz is null or committed_at > sqlc.narg(from_at)::pg_catalog.timestamptz) and committed_at <= sqlc.arg(to_at)::pg_catalog.timestamptz limit sqlc.arg(max_rows)::bigint;

-- name: WindowChangedFiles :many
select f.path, count(distinct f.sha)::int as commits from element_commit_files f
where f.service_id = sqlc.arg(service_id)::uuid and f.sha in (select sha from element_commits where service_id = sqlc.arg(service_id)::uuid
	and (sqlc.narg(from_at)::pg_catalog.timestamptz is null or committed_at > sqlc.narg(from_at)::pg_catalog.timestamptz) and committed_at <= sqlc.arg(to_at)::pg_catalog.timestamptz)
group by f.path order by 2 desc, 1 limit 2000;

-- name: CalendarMeetings :many
select m.id::text, b.id::text as body_id, b.name, b.kind, m.scheduled_at, m.status,
	(select count(*) from meeting_items i where i.tenant_id = m.tenant_id and i.meeting_id = m.id) as items
from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
where b.kind = any(sqlc.arg(kinds)::text[]) and m.status <> 'cancelled' and m.scheduled_at >= sqlc.arg(range_start)::pg_catalog.timestamptz and m.scheduled_at < sqlc.arg(range_end)::pg_catalog.timestamptz
order by m.scheduled_at;

-- name: CalendarApplications :many
select distinct r.source_id::text as change_id, a.element_id::text as application_id, coalesce(a.code, '')::text as code, ae.title
from relations r join ext_application a on a.tenant_id = r.tenant_id and a.element_id = r.target_id
join elements ae on ae.tenant_id = a.tenant_id and ae.id = a.element_id
  and (ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))
where r.source_id::text = any(sqlc.arg(ids)::text[]) order by 3;

-- name: CabMeetingBefore :one
select (exists (select 1 from meeting_items i join meetings m on m.tenant_id = i.tenant_id and m.id = i.meeting_id
		join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
		where i.element_id::text = sqlc.arg(change_id)::text and m.status <> 'cancelled' and b.kind = any(sqlc.arg(kinds)::text[]))
	or exists (select 1 from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
		where b.kind = any(sqlc.arg(kinds)::text[]) and m.status = 'planned' and m.scheduled_at >= now() and m.scheduled_at <= sqlc.arg(window_start)::pg_catalog.timestamptz))::boolean as covered;

-- name: CalendarChangeElements :many
select e.id::text, e.ref, e.title, coalesce(st.name, '')::text as phase, coalesce(o.name, e.fields->>sqlc.arg(class_key)::text, '')::text as class,
	coalesce(e.fields->>sqlc.arg(start_key)::text, '')::text as window_start, coalesce(e.fields->>sqlc.arg(end_key)::text, '')::text as window_end,
	coalesce(c.number, '')::text as number, (c.authorized_at is not null)::boolean as authorized, coalesce(c.authorized_via, '')::text as via
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'change'
left join options st on st.tenant_id = e.tenant_id and st.id = e.state_id
left join options o on o.tenant_id = e.tenant_id and o.id::text = e.fields->>sqlc.arg(class_key)::text
left join changes c on c.tenant_id = e.tenant_id and c.element_id = e.id
where e.deleted_at is null and jsonb_exists(e.fields, sqlc.arg(start_key)::text)
	and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
order by e.fields->>sqlc.arg(start_key)::text, e.ref;
