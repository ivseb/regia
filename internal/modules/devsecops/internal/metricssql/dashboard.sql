-- name: DashAssets :many
select distinct r.target_id::text as application_id, e.ref::text as ref, e.title::text as title from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key in (sqlc.arg(composed_of)::text, sqlc.arg(uses)::text)
join ext_logical_asset x on x.tenant_id = r.tenant_id and x.element_id = r.source_id
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
where r.target_id = any(sqlc.arg(applications)::uuid[]) order by 3, 2;

-- Per ogni installazione e istante, le analisi che valevano allora (l'ultima di ogni scanner sulla versione che girava).
-- name: DashScanSets :many
with inst as (select * from unnest(sqlc.arg(services)::uuid[], sqlc.arg(environments)::uuid[], sqlc.arg(since)::timestamptz[]) with ordinality as i(sid, eid, since, n)),
run as (
	select i.n, i.sid, i.since, p.k, p.t, v.version from inst i cross join unnest(sqlc.arg(points)::timestamptz[]) with ordinality as p(t, k)
	cross join lateral (select d.version from deployments d where d.service_id = i.sid and d.environment_id = i.eid
		and d.status in ('succeeded', 'running') and d.started_at <= p.t order by d.started_at desc limit 1) v
),
vers as (select distinct sid, lower(version) as v from run),
rep as (select vers.sid, vers.v, r.id, r.scanner, r.scanned_at from vers join vuln_reports r on r.service_id = vers.sid and lower(r.version) = vers.v),
valid as (
	select distinct on (run.n, run.k, rep.scanner) run.n, run.k, rep.id, rep.scanned_at from run
	join rep on rep.sid = run.sid and rep.v = lower(run.version) and rep.scanned_at <= run.t
	order by run.n, run.k, rep.scanner, rep.scanned_at desc
)
select n::int - 1 as installation, k::int - 1 as point, array_agg(id::text order by id)::text[] as reports, case when true then min(scanned_at) end as scanned_at from valid group by 1, 2
union all
-- la versione che gira adesso com'era al suo arrivo: per ogni scanner l'ultima analisi di prima, o la prima di dopo
select n::int - 1, -1, array_agg(id::text order by id)::text[], case when true then max(scanned_at) end from (
	select distinct on (run.n, rep.scanner) run.n, rep.id, rep.scanned_at, rep.scanner from run
	join rep on rep.sid = run.sid and rep.v = lower(run.version) where run.k = sqlc.arg(last_point)::bigint + 1
	order by run.n, rep.scanner, rep.scanned_at > run.since, abs(extract(epoch from rep.scanned_at - run.since))) x group by 1;

-- La stessa versione può avere un rilascio con l'ambiente e uno senza: è un arrivo solo.
-- name: DashArrivals :many
select * from (select distinct on (a.service_id, a.environment_id, lower(a.version)) a.service_id::text as service_id, e.name as environment, a.version, coalesce(a.release_id::text, '')::text as release_id, a.arrived_at as at, coalesce(c.number, r.change_number, '')::text as change_number, coalesce(c.title, '')::text as change_title
	from (select tenant_id, release_id, service_id, version, environment_id, arrived_at from release_arrivals
		union all
		select d.tenant_id, null, d.service_id, min(d.version), d.environment_id, min(d.started_at) from deployments d
		where d.service_id = any(sqlc.arg(services)::uuid[]) and d.status = 'succeeded'
		  and not exists (select 1 from releases r where r.tenant_id = d.tenant_id and r.service_id = d.service_id and lower(r.version) = lower(d.version) and r.withdrawn_at is null)
		group by d.tenant_id, d.service_id, lower(d.version), d.environment_id) a join environments e on e.tenant_id = a.tenant_id and e.id = a.environment_id and not e.ignored and not e.temporary
	left join releases r on r.tenant_id = a.tenant_id and r.id = a.release_id
	left join changes c on c.tenant_id = r.tenant_id and c.kind <> 'version' and c.id = coalesce(r.change_id, (select rc.change_id from release_changes rc
		join changes c2 on c2.tenant_id = rc.tenant_id and c2.id = rc.change_id and c2.kind <> 'version' where rc.release_id = r.id order by c2.created_at desc limit 1))
	where a.service_id = any(sqlc.arg(services)::uuid[]) and a.arrived_at >= sqlc.arg(since) and r.withdrawn_at is null
	order by a.service_id, a.environment_id, lower(a.version), a.arrived_at, c.id nulls last) x order by at desc, 4 limit sqlc.arg(max_releases)::bigint;
