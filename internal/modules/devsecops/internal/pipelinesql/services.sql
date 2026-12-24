-- name: ServiceIDByName :one
select id from services where lower(name) = lower(sqlc.arg(name));

-- name: ServicesOfProjects :many
-- Le parti che corrispondono ai progetti di un altro strumento: stesso repository, o stesso nome dell'ultimo pezzo.
select p.project::text as project, s.id::text as id, s.name, coalesce(s.application_element_id::text, '')::text as application_id, coalesce(e.title, '')::text as application
from unnest(sqlc.arg(projects)::text[]) as p(project)
join lateral (
  select s.* from services s
  where s.archived_at is null and (lower(s.repository) = lower(p.project) or lower(s.name) in (lower(p.project), lower(regexp_replace(p.project, '^.*/', ''))))
  order by lower(s.repository) = lower(p.project) desc nulls last, lower(s.name) limit 1
) s on true
left join elements e on e.tenant_id = s.tenant_id and e.id = s.application_element_id;

-- name: ServiceForImport :one
select s.id::text as id, coalesce(s.application_element_id::text, '')::text as application_id from services s where lower(s.name) = lower(sqlc.arg(name)) and s.archived_at is null;

-- name: VersionRunningAt :one
-- La versione installata nel momento indicato (la produzione prima degli altri ambienti) o, se non risulta installata,
-- l'ultima pubblicata fino ad allora. Vuota se non c'è.
select coalesce(
  (select d.version from deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
    where d.service_id = sqlc.arg(service_id)::uuid and d.status in ('succeeded', 'running') and d.started_at <= sqlc.arg(at)
    order by e.is_production desc, e.ordinal desc, d.started_at desc limit 1),
  (select r.version from releases r where r.service_id = sqlc.arg(service_id)::uuid and r.released_at <= sqlc.arg(at) and r.withdrawn_at is null
    order by r.released_at desc, r.id desc limit 1), '')::text as version;
