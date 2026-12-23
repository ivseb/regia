-- name: InstallationDeclared :one
-- Ciò che vale e ciò che la pipeline aveva detto l'ultima volta. first: qui non era mai uscito niente prima di adesso.
select i.id::text as id, i.addresses, coalesce(i.platform_id::text, '')::text as platform_id, i.platform_said, i.declared, i.declared_at, i.declared_kept, i.exposure,
  ((select count(*) from (select 1 from deployments d where d.tenant_id = i.tenant_id and d.service_id = i.service_id and d.environment_id = i.environment_id
    and d.status = 'succeeded' limit 2) x) < 2)::boolean as first
from installations i where i.service_id = sqlc.arg(service_id) and i.environment_id = sqlc.arg(environment_id) for update;

-- name: InstallationDeclare :exec
update installations set addresses = sqlc.arg(addresses), url = nullif(sqlc.arg(url)::text, ''), exposure = sqlc.arg(exposure), platform_id = sqlc.narg(platform_id)::uuid,
  platform_said = sqlc.arg(platform_said), declared = sqlc.arg(declared), declared_at = sqlc.arg(at), declared_kept = sqlc.arg(kept),
  opened_at = coalesce(sqlc.narg(opened_at), opened_at), updated_at = now()
where id::text = sqlc.arg(id)::text;

-- name: PlatformByName :one
-- La piattaforma che le persone o le pipeline chiamano così. Il nome scritto da una persona vince su un nome tecnico.
select p.id::text as id, p.name from platforms p
where p.archived_at is null and (lower(p.name) = sqlc.arg(folded)::text or sqlc.arg(folded)::text = any(p.aliases))
order by (lower(p.name) = sqlc.arg(folded)::text) desc, p.created_at limit 1;

-- name: PlatformFromPipeline :one
insert into platforms (name, kind, provider, from_pipeline) values (sqlc.arg(name), sqlc.arg(kind), sqlc.arg(provider), true) returning id::text;

-- name: PlatformGuards :many
-- Le protezioni che bloccano, per piattaforma.
select t.platform_id::text as platform_id, t.protection_id::text as protection_id from protection_targets t
join protections p on p.tenant_id = t.tenant_id and p.id = t.protection_id and p.mode = 'block' and p.archived_at is null
where t.platform_id is not null;
