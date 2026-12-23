-- name: Platforms :many
-- Le piattaforme con ciò che ci gira. Le applicazioni riservate che chi legge non vede non si contano.
select p.id::text as id, p.name, p.kind, p.provider, p.location, p.patched_by, coalesce(p.team_id::text, '')::text as team_id, coalesce(t.name, '')::text as team,
  p.end_of_support, p.note, count(distinct i.id)::int as installations, count(distinct ae.id)::int as applications,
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
update platforms set name = sqlc.arg(name), kind = sqlc.arg(kind), provider = sqlc.arg(provider), location = sqlc.arg(location), patched_by = sqlc.arg(patched_by),
  team_id = sqlc.narg(team_id)::uuid, end_of_support = sqlc.narg(end_of_support)::date, note = sqlc.arg(note), updated_at = now()
where id::text = sqlc.arg(id)::text and archived_at is null;

-- name: PlatformArchive :execrows
update platforms set archived_at = now(), updated_at = now() where id::text = sqlc.arg(id)::text and archived_at is null;

-- name: PlatformInUse :one
select count(*)::int from installations where platform_id::text = sqlc.arg(id)::text and retired_at is null;

-- name: TeamKnown :one
select exists (select 1 from org_units where id::text = sqlc.arg(id)::text and not archived);
