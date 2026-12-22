-- name: BoardRunning :many
select run.service_id, run.environment_id, run.name, run.is_production, run.ordinal, run.version, run.started_at,
	coalesce(r.commit, '')::text as commit, coalesce(r.id::text, '')::text as release_id, coalesce(nullif(run.digest, ''), r.digest, '')::text as digest
from (select distinct on (d.service_id, d.environment_id) d.service_id, d.environment_id, e.name, e.ordinal, e.is_production,
        d.version, d.started_at, d.release_id, d.digest
      from deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
      where d.service_id = any(sqlc.arg(services)::uuid[]) and d.status = 'succeeded' and not e.ignored and not e.temporary
      order by d.service_id, d.environment_id, d.started_at desc, d.id desc) run
left join lateral (select r.id, r.commit, r.digest from releases r where r.service_id = run.service_id and r.version = run.version
   and (run.release_id = r.id or (run.release_id is null and r.withdrawn_at is null and (r.environment_id = run.environment_id or r.environment_id is null)
     and (coalesce(run.digest, '') = '' or r.digest = run.digest) and r.released_at <= run.started_at))
   order by r.released_at desc, r.id desc limit 1) r on true
order by run.ordinal, run.name;

-- name: BoardWaiting :many
select w.service_id, e.id as environment_id, e.name, e.is_production, w.version, w.at, w.approved_at, w.note, coalesce(w.change_id::text, '')::text as change_id, w.external_ref
from deployments_waiting w join environments e on e.tenant_id = w.tenant_id and e.id = w.environment_id
where w.service_id = any(sqlc.arg(services)::uuid[]) and not e.ignored and not e.temporary order by e.ordinal, e.name;

-- name: BoardCandidates :many
select rc.service_id, rc.version, rc.state, rc.commit, coalesce(rc.change_id::text, '')::text as change_id, coalesce(rc.approved_by, '')::text as approved_by, rc.approved_at,
	coalesce(rc.pull_request, '')::text as pull_request, coalesce(rc.url, '')::text as url,
	(case when rc.checks = '[]'::jsonb then coalesce(cr.checks, '[]'::jsonb) else rc.checks end)::jsonb as checks, rc.planned_for, rc.at
from release_candidates rc
left join lateral (select c.checks from check_runs c where c.service_id = rc.service_id and rc.commit <> '' and c.commit = rc.commit order by c.at desc limit 1) cr on true
where rc.service_id = any(sqlc.arg(services)::uuid[]) and rc.state <> 'withdrawn' order by rc.at desc;

-- Le ultime versioni pubblicate: una riga per versione anche se il rilascio è stato dichiarato in più ambienti, con
-- l'arrivo in produzione e ciò che c'era prima.
-- name: BoardReleases :many
with v as (
	select distinct on (r.service_id, lower(r.version)) r.* from releases r
	where r.service_id = any(sqlc.arg(services)::uuid[]) and r.withdrawn_at is null order by r.service_id, lower(r.version), r.released_at, r.id
), ranked as (select v.*, row_number() over (partition by v.service_id order by v.released_at desc, v.id desc) as n from v)
select v.service_id, v.id, v.version, coalesce(v.commit, '')::text as commit,
	coalesce(v.change_id, (select rc.change_id from release_changes rc where rc.release_id = v.id order by rc.change_id limit 1)) as change_id,
	coalesce(v.approved_by, ap.approved_by, '')::text as approved_by, coalesce(v.approved_at, ap.approved_at) as approved_at, coalesce(v.pull_request, '')::text as pull_request, coalesce(v.release_url, '')::text as release_url,
	v.checks, v.planned_for, v.released_at,
	case when arr.at is null then null else arr.at end as arrived_at, coalesce(arr.envs, '{}')::text[] as arrived_envs, coalesce(prev.version, '')::text as previous, coalesce(arr.recorded, '{}')::text[] as recorded_envs, coalesce(v.digest, '')::text as digest
from ranked v
left join lateral (select x.approved_by, x.approved_at from release_approvals x where x.release_id = v.id order by x.approved_at limit 1) ap on true
left join lateral (select min(d.started_at) as at, array_agg(distinct e.name) as envs,
       array_agg(distinct e.name) filter (where d.status = 'succeeded' and d.version = v.version and (coalesce(d.digest, '') = '' or coalesce(v.digest, '') = '' or d.digest = v.digest) and (d.change_id is null or v.change_id is null or d.change_id = v.change_id)) as recorded from deployments d
	join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id and e.is_production and not e.ignored
	where d.service_id = v.service_id and lower(d.version) = lower(v.version) and d.status in ('succeeded', 'running')) arr on true
left join lateral (select d.version from deployments d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id and e.is_production and not e.ignored
	where d.service_id = v.service_id and d.status in ('succeeded', 'running') and lower(d.version) <> lower(v.version) and d.started_at < arr.at
	order by d.started_at desc limit 1) prev on true
where v.n <= sqlc.arg(max_releases)::bigint order by v.service_id, v.released_at desc, v.id desc;

-- Il ramo principale lo dice l'evento o il connettore; i rami chiusi servono solo a contarli.
-- name: BoardBranches :many
select b.service_id, b.id, b.ref, b.kind, coalesce(b.number, 0)::int as number, b.title, b.target, b.state, b.origin, b.commit, b.ahead, b.behind,
	(b.is_default or exists (select 1 from connector_repositories cr where cr.tenant_id = b.tenant_id and cr.mapping_status = 'confirmed' and cr.default_branch = b.ref
		and (lower(cr.service_name) = lower(sv.name) or lower(cr.full_name) = lower(coalesce(sv.repository, '')))))::boolean as is_default,
	b.environment, b.url, b.opened_at, b.last_at, b.source
from branches b join services sv on sv.tenant_id = b.tenant_id and sv.id = b.service_id
where b.service_id = any(sqlc.arg(services)::uuid[]) and b.last_at > now() - interval '400 days' order by b.last_at desc;

-- name: BoardLastRuns :many
with last as (
	select distinct on (c.service_id, regexp_replace(coalesce(c.ref, ''), '^refs/heads/', '')) c.service_id, regexp_replace(coalesce(c.ref, ''), '^refs/heads/', '') as ref, c.commit, c.at
	from check_runs c where c.service_id = any(sqlc.arg(services)::uuid[]) and coalesce(c.ref, '') <> '' and c.at > now() - interval '400 days'
	order by c.service_id, regexp_replace(coalesce(c.ref, ''), '^refs/heads/', ''), c.at desc
)
select l.service_id, l.ref::text as ref, l.at, bool_or(c.verdict = 'failed')::boolean as failed, jsonb_agg(c.checks order by c.at)::jsonb as checks, (array_agg(coalesce(c.url, '') order by (c.verdict = 'failed') desc, c.at desc))[1]::text as url
from last l join check_runs c on c.service_id = l.service_id and c.commit = l.commit and regexp_replace(coalesce(c.ref, ''), '^refs/heads/', '') = l.ref
group by 1, 2, 3;

-- name: BoardActiveRuns :many
select distinct on (service_id, ref) service_id, ref, at, status, checks, coalesce(url, '')::text as url from check_runs_active
where service_id = any(sqlc.arg(services)::uuid[]) and ref <> '' and at > sqlc.arg(since) order by service_id, ref, at desc;

-- name: BoardCommitCounts :many
select c.service_id, case when true then max(c.committed_at) end as last_commit, (count(*) filter (where c.committed_at > l.at))::int as unreleased, (count(*) filter (where c.committed_at > greatest(l.at, i.at)))::int as pending
from service_commits c
left join (select service_id, max(released_at) as at from releases where service_id = any(sqlc.arg(services)::uuid[]) and withdrawn_at is null group by 1) l on l.service_id = c.service_id
left join (select d.service_id, max(d.started_at) as at from deployments d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id and not e.temporary
	where d.service_id = any(sqlc.arg(services)::uuid[]) and d.status = 'succeeded'
	  and not exists (select 1 from releases r where r.tenant_id = d.tenant_id and r.service_id = d.service_id and lower(r.version) = lower(d.version))
	group by 1) i on i.service_id = c.service_id
where c.service_id = any(sqlc.arg(services)::uuid[]) group by 1;

-- name: BoardLastScanned :many
select distinct on (service_id) service_id, version, commit from vuln_reports
where service_id = any(sqlc.arg(services)::uuid[]) and branch = '' order by service_id, scanned_at desc;
