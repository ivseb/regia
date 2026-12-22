-- name: DoraHasProduction :one
select exists (select 1 from environments where is_production);

-- Il perimetro dipende dall'ambito: tenant (tutto), servizio, applicazione, team (applicazioni del team) o asset
-- (applicazioni che lo compongono). Il deploy di un connettore della stessa versione di un rilascio (entro 12 ore,
-- nello stesso ambiente) si conta una volta sola.
-- name: DoraEnvDeploys :many
select e.name, e.is_production, count(*)::int as deploys, count(distinct d.service_id)::int as services
from deployments d
join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
join application_release_services sv on sv.tenant_id = d.tenant_id and sv.id = d.service_id
where d.service_id is not null and d.status = 'succeeded' and d.started_at >= sqlc.arg(start_at) and d.started_at < sqlc.arg(end_at)
  and (case sqlc.arg(scope)::text
    when 'service' then d.service_id::text = sqlc.arg(subject)::text
    when 'application' then coalesce(d.application_element_id, sv.application_element_id)::text = sqlc.arg(subject)::text
    when 'team' then coalesce(d.application_element_id, sv.application_element_id) in (select a.element_id from ext_application a where a.owner_team_id::text = sqlc.arg(subject)::text)
    when 'asset' then coalesce(d.application_element_id, sv.application_element_id) in (select r.target_id from relations r
      join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key in (sqlc.arg(composed_of)::text, sqlc.arg(uses)::text)
      where r.source_id::text = sqlc.arg(subject)::text)
    else true end)
  and not (coalesce(d.source, '') <> 'release' and d.release_id is null and exists (
    select 1 from deployments r where r.tenant_id = d.tenant_id and r.service_id = d.service_id and r.environment_id = d.environment_id
      and r.source = 'release' and lower(r.version) = lower(d.version) and abs(extract(epoch from r.started_at - d.started_at)) <= 43200))
group by e.id, e.name, e.is_production, e.ordinal
order by e.ordinal, e.name;
