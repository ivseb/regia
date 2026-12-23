-- name: Platforms :many
-- Le piattaforme con ciò che ci gira. Le applicazioni riservate che chi legge non vede non si contano.
select p.id::text as id, p.name, p.kind, p.provider, p.location, p.patched_by, coalesce(p.team_id::text, '')::text as team_id, coalesce(t.name, '')::text as team,
  p.end_of_support, p.note, p.aliases, p.from_pipeline, (count(distinct i.id) filter (where s.id is not null))::int as installations, count(distinct ae.id)::int as applications,
  (count(distinct ae.id) filter (where i.exposure = 'internet'))::int as open_applications
from platforms p
left join org_units t on t.tenant_id = p.tenant_id and t.id = p.team_id
left join installations i on i.tenant_id = p.tenant_id and i.platform_id = p.id and i.retired_at is null
left join services s on s.tenant_id = i.tenant_id and s.id = i.service_id and s.archived_at is null
left join elements ae on ae.tenant_id = s.tenant_id and ae.id = s.application_element_id and ae.deleted_at is null
  and (ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))
where p.archived_at is null
group by p.tenant_id, p.id, t.name
order by lower(p.name);

-- name: PlatformInsert :one
insert into platforms (name, kind, provider, location, patched_by, team_id, end_of_support, note)
values (sqlc.arg(name), sqlc.arg(kind), sqlc.arg(provider), sqlc.arg(location), sqlc.arg(patched_by), sqlc.narg(team_id)::uuid, sqlc.narg(end_of_support)::date, sqlc.arg(note))
returning id::text;

-- name: PlatformUpdate :execrows
-- Le pipeline continuano a usare il nome di prima: resta fra gli altri nomi, così non ne nasce una seconda.
update platforms set aliases = case when lower(name) <> lower(sqlc.arg(name)::text) and not lower(name) = any(aliases) then aliases || lower(name) else aliases end,
  from_pipeline = false, name = sqlc.arg(name)::text, kind = sqlc.arg(kind), provider = sqlc.arg(provider), location = sqlc.arg(location), patched_by = sqlc.arg(patched_by),
  team_id = sqlc.narg(team_id)::uuid, end_of_support = sqlc.narg(end_of_support)::date, note = sqlc.arg(note), updated_at = now()
where id::text = sqlc.arg(id)::text and archived_at is null;

-- name: PlatformArchive :execrows
update platforms set archived_at = now(), updated_at = now() where id::text = sqlc.arg(id)::text and archived_at is null;

-- name: PlatformAbsorb :execrows
-- Due nomi per la stessa piattaforma: l'altra prende il nome di questa fra i suoi.
update platforms t set aliases = (select array_agg(distinct x) from unnest(t.aliases || f.aliases || lower(f.name)) x), updated_at = now()
from platforms f where f.id::text = sqlc.arg(id)::text and f.archived_at is null and t.id::text = sqlc.arg(into_id)::text and t.archived_at is null and t.id <> f.id;

-- name: PlatformAlsoCalled :execrows
-- La pipeline chiama così una piattaforma che Regia conosce già con un altro nome.
update platforms set aliases = array_append(aliases, lower(sqlc.arg(name)::text)), updated_at = now()
where id::text = sqlc.arg(id)::text and archived_at is null and not lower(sqlc.arg(name)::text) = any(aliases);

-- name: PlatformMoveInstallations :execrows
update installations set platform_id = sqlc.arg(into_id)::uuid, updated_at = now() where platform_id = sqlc.arg(id)::uuid;

-- name: PlatformMoveProtections :exec
with moved as (delete from protection_targets where platform_id = sqlc.arg(id)::uuid returning protection_id)
insert into protection_targets (protection_id, platform_id) select distinct protection_id, sqlc.arg(into_id)::uuid from moved m
where not exists (select 1 from protection_targets t where t.protection_id = m.protection_id and t.platform_id = sqlc.arg(into_id)::uuid);

-- name: PlatformInUse :one
select count(*)::int from installations i join services s on s.tenant_id = i.tenant_id and s.id = i.service_id and s.archived_at is null
where i.platform_id::text = sqlc.arg(id)::text and i.retired_at is null;

-- name: TeamKnown :one
select exists (select 1 from org_units where id::text = sqlc.arg(id)::text and not archived);
