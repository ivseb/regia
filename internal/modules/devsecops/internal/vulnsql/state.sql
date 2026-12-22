-- name: ProductionDeployments :many
select distinct on (d.service_id) d.service_id::text as service_id, d.version, d.started_at, coalesce(d.release_id::text, rr.id::text, '')::text as release_id
from deployments d
join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id and e.is_production
left join lateral (
  select r.id from releases r left join environments re on re.tenant_id = r.tenant_id and re.id = r.environment_id
  where r.service_id = d.service_id and lower(r.version) = lower(d.version) and r.released_at <= sqlc.arg(at)::pg_catalog.timestamptz
    and (r.environment_id is null or re.is_production)
  order by (r.environment_id is not null) desc, r.released_at desc limit 1) rr on d.release_id is null
left join installations i on i.tenant_id = d.tenant_id and i.service_id = d.service_id and i.environment_id = d.environment_id
where d.service_id = any(sqlc.arg(service_ids)::uuid[]) and d.status in ('succeeded', 'running') and d.started_at <= sqlc.arg(at)::pg_catalog.timestamptz
  and (i.retired_at is null or i.retired_at > sqlc.arg(at)::pg_catalog.timestamptz or i.retired_at < d.started_at)
order by d.service_id, d.started_at desc;

-- name: LastProductionArrivals :many
select r.service_id::text as service_id, max(r.arrived_at)::pg_catalog.timestamptz as last_at from release_arrivals r
join environments e on e.tenant_id = r.tenant_id and e.id = r.environment_id and e.is_production
where r.service_id = any(sqlc.arg(service_ids)::uuid[]) and r.arrived_at <= sqlc.arg(at)::pg_catalog.timestamptz group by 1;

-- name: ReleaseChecks :many
select service_id::text as service_id, checks from releases where id = any(sqlc.arg(release_ids)::uuid[]);

-- name: RuntimeComponents :many
with cur as (select * from unnest(sqlc.arg(service_ids)::uuid[], sqlc.arg(versions)::text[]) c(sid, v))
select distinct b.service_id::text as service_id, lower(c.name)::text as name, coalesce(c.version, '')::text as version
from sboms b join cur on cur.sid = b.service_id and lower(b.version) = lower(cur.v)
join sbom_components sc on sc.tenant_id = b.tenant_id and sc.sbom_id = b.id
join components c on c.tenant_id = sc.tenant_id and c.id = sc.component_id
where lower(c.name) = any(sqlc.arg(names)::text[]) order by 1, 2, 3;
