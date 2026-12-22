-- name: ReleaseOrigin :one
select service_id::text as service_id, environment_id, version, released_at from releases where id = $1;

-- name: FirstSuccessfulDeploy :one
select case when true then min(started_at) end as first_at from deployments where service_id = sqlc.arg(service_id)::uuid and environment_id = sqlc.narg(environment_id)::uuid
	and lower(version) = lower(sqlc.arg(version)::text) and status = 'succeeded';

-- name: PreviousRelease :one
select x.at, x.version from (
	select d.started_at as at, d.version from deployments d
	where d.service_id = sqlc.arg(service_id)::uuid and d.environment_id = sqlc.narg(environment_id)::uuid and d.status = 'succeeded' and d.started_at < sqlc.arg(before)::pg_catalog.timestamptz and lower(d.version) <> lower(sqlc.arg(version)::text)
	union all
	select r.released_at, r.version from releases r
	where r.service_id = sqlc.arg(service_id)::uuid and (sqlc.narg(environment_id)::uuid is null or r.environment_id = sqlc.narg(environment_id)::uuid) and r.released_at < sqlc.arg(before)::pg_catalog.timestamptz and lower(r.version) <> lower(sqlc.arg(version)::text)
) x order by x.at desc limit 1;

-- name: WindowCommitItems :many
select e.id::text, coalesce(e.ref, '')::text as ref, e.title, t.key, t.name, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
	x.n, exists (select 1 from element_commits l where l.element_id = x.element_id and l.service_id = sqlc.arg(service_id)::uuid and l.committed_at > sqlc.arg(to_at)::pg_catalog.timestamptz) as continues
from (select c.element_id, count(*)::int as n, max(c.committed_at) as last_at from element_commits c
	where c.service_id = sqlc.arg(service_id)::uuid and (sqlc.narg(from_at)::pg_catalog.timestamptz is null or c.committed_at > sqlc.narg(from_at)::pg_catalog.timestamptz) and c.committed_at <= sqlc.arg(to_at)::pg_catalog.timestamptz
	group by c.element_id) x
join elements e on e.tenant_id = app_tenant() and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
order by x.last_at desc, e.id limit sqlc.arg(max_rows)::bigint;

-- name: ElementProductionRows :many
select l.element_id::text as element_id, sv.name, l.first_at, l.last_at, case when true then p.version end as version, case when true then p.at end as at, case when true then p.release_id end as release_id
from (select element_id, service_id, min(committed_at) as first_at, max(committed_at) as last_at from element_commits
	where element_id = any(sqlc.arg(ids)::uuid[]) group by element_id, service_id) l
join application_release_services sv on sv.tenant_id = app_tenant() and sv.id = l.service_id
left join lateral (
	select x.version, x.at, x.release_id from (
		select d.version, d.started_at as at, coalesce(d.release_id, (select r.id from releases r where r.service_id = d.service_id
			and r.environment_id is null and lower(r.version) = lower(d.version)))::text as release_id, 0 as pri from deployments d
		join environments en on en.tenant_id = d.tenant_id and en.id = d.environment_id and en.is_production
		where d.service_id = l.service_id and d.status = 'succeeded' and d.started_at >= l.last_at
		union all
		select r.version, r.released_at, r.id::text, 1 from releases r
		join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id and en.is_production
		where r.service_id = l.service_id and r.released_at >= l.last_at
	) x
	-- Un gemello (la stessa versione già in produzione prima del commit) non contiene il commit.
	where not exists (select 1 from deployments d0
		join environments e0 on e0.tenant_id = d0.tenant_id and e0.id = d0.environment_id and e0.is_production
		where d0.service_id = l.service_id and d0.status = 'succeeded' and lower(d0.version) = lower(x.version) and d0.started_at < l.last_at)
	order by x.at, x.pri limit 1
) p on true
order by 1, 2;

-- name: ProductionDescendants :many
with recursive d(id, depth) as (
	select e.id, 0 from elements e where e.id = sqlc.arg(element_id)::uuid
	union all
	select c.id, d.depth + 1 from elements c join d on c.parent_id = d.id
	where c.tenant_id = app_tenant() and c.deleted_at is null and (c.confidential_root_id is null or conf_viewer_ok(c.confidential_root_id)) and d.depth < 5
)
select e.id::text, coalesce(e.ref, '')::text as ref, e.title, t.key, t.name, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category
from d join elements e on e.tenant_id = app_tenant() and e.id = d.id
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where d.depth > 0 and coalesce(o.category, '') <> 'cancelled'
	and exists (select 1 from element_commits c where c.element_id = e.id)
order by sp.key, e.number limit sqlc.arg(max_rows)::bigint;
