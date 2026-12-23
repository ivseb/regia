-- name: InstallationEnvironments :many
select e.name from environments e where exists (select 1 from installations i
	where i.tenant_id = e.tenant_id and i.environment_id = e.id) order by e.ordinal desc, e.name;

-- name: InstallationMark :exec
insert into installations (tenant_id, service_id, environment_id, signal_at) values (app_tenant(), sqlc.arg(service_id), sqlc.arg(environment_id), sqlc.arg(at))
on conflict (tenant_id, service_id, environment_id) do update
set signal_at = greatest(installations.signal_at, sqlc.arg(at)),
	retired_at = case when installations.retired_at < sqlc.arg(at) then null else installations.retired_at end,
	retired_by = case when installations.retired_at < sqlc.arg(at) then null else installations.retired_by end,
	retired_note = case when installations.retired_at < sqlc.arg(at) then '' else installations.retired_note end,
	updated_at = case when installations.retired_at < sqlc.arg(at) then now() else installations.updated_at end;

-- name: InstallationLock :one
select service_id, (retired_at is not null)::boolean as retired, addresses, coalesce(platform_id::text, '')::text as platform_id from installations where id::text = sqlc.arg(id)::text for update;

-- Gli argomenti assenti non cambiano la riga; gli indirizzi si sostituiscono tutti insieme, con il primo e il più
-- aperto già calcolati. set_platform distingue «toglila» da «non cambiarla».
-- name: InstallationDetailsUpdate :exec
update installations set addresses = coalesce(sqlc.narg(addresses)::jsonb, addresses),
	url = case when sqlc.narg(addresses)::jsonb is null then url else nullif(sqlc.arg(url)::text, '') end,
	exposure = case when sqlc.narg(addresses)::jsonb is null then exposure else sqlc.arg(exposure)::text end,
	platform_id = case when sqlc.arg(set_platform)::boolean then sqlc.narg(platform_id)::uuid else platform_id end,
	platform_said = case when sqlc.arg(set_platform)::boolean then '' else platform_said end, declared_kept = declared_kept or sqlc.arg(kept)::boolean,
	note = coalesce(sqlc.narg(note)::text, note), updated_at = now() where id::text = sqlc.arg(id)::text;

-- name: InstallationPlatformKnown :one
select exists (select 1 from platforms where id::text = sqlc.arg(id)::text and archived_at is null);

-- name: InstallationRetire :exec
update installations set retired_at = sqlc.arg(retired_at), retired_by = sqlc.narg(retired_by), retired_note = sqlc.arg(retired_note), updated_at = now() where id::text = sqlc.arg(id)::text;

-- name: InstallationRestore :exec
update installations set retired_at = null, retired_by = null, retired_note = '', updated_at = now() where id::text = sqlc.arg(id)::text;

-- name: InstallationServiceName :one
select name from services where (id::text = sqlc.arg(service)::text or lower(name) = lower(sqlc.arg(service)::text)) and archived_at is null
  and not exists (select 1 from elements ap where ap.tenant_id = services.tenant_id and ap.id = services.application_element_id and ap.confidential_root_id is not null and not conf_viewer_ok(ap.confidential_root_id));

-- Un filtro vuoto non restringe. active tiene fuori i servizi archiviati, readable le applicazioni riservate a chi non le vede.
-- name: InstallationsRead :many
select i.id::text as id, sv.id::text as service_id, sv.name as service, ae.ref as app_ref, ae.title as app,
	coalesce(a.origin, 'internal')::text as app_origin, t.name as team, e.name as environment, e.is_production, e.ignored,
	i.url, i.exposure, i.note, d.version, d.started_at, coalesce(d.source, 'pipeline')::text as source, coalesce(rel.id::text, '')::text as release_id, c.number as change,
	coalesce(d.requested_by, rel.requested_by, '')::text as requested_by, coalesce(d.approved_by, rel.approved_by, '')::text as approved_by,
	coalesce(d.approved_at, rel.approved_at)::timestamptz as approved_at,
	i.retired_at, m.display_name as retired_by, i.retired_note, i.addresses, coalesce(pf.id::text, '')::text as platform_id, pf.name as platform, i.platform_said, i.declared_at
from installations i
join services sv on sv.tenant_id = i.tenant_id and sv.id = i.service_id
left join elements ae on ae.tenant_id = sv.tenant_id and ae.id = sv.application_element_id and ae.deleted_at is null
left join ext_application a on a.tenant_id = ae.tenant_id and a.element_id = ae.id
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
join environments e on e.tenant_id = i.tenant_id and e.id = i.environment_id
join lateral (select * from deployments d where d.service_id = i.service_id and d.environment_id = i.environment_id
	and d.status in ('succeeded', 'running') order by d.started_at desc limit 1) d on true
left join lateral (select r.* from releases r where r.service_id = d.service_id and lower(r.version) = lower(d.version)
	and (r.environment_id is null or r.environment_id = d.environment_id)
	order by (r.id = d.release_id) desc nulls last, (r.environment_id is not null) desc, r.released_at desc limit 1) rel on true
left join changes c on c.tenant_id = i.tenant_id and c.id = coalesce(d.change_id, rel.change_id)
left join members m on m.tenant_id = i.tenant_id and m.id = i.retired_by
left join platforms pf on pf.tenant_id = i.tenant_id and pf.id = i.platform_id
where (sqlc.arg(id)::text = '' or i.id::text = sqlc.arg(id)::text)
	and (sqlc.arg(service)::text = '' or i.service_id::text = sqlc.arg(service)::text)
	and (sqlc.arg(application)::text = '' or sv.application_element_id::text = sqlc.arg(application)::text)
	and (sqlc.arg(environment)::text = '' or lower(e.name) = lower(sqlc.arg(environment)::text))
	and (not sqlc.arg(active)::boolean or sv.archived_at is null)
	and (not sqlc.arg(readable)::boolean or ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))
	and (sqlc.arg(team)::text = '' or coalesce(a.owner_team_id::text, 'none') = sqlc.arg(team)::text)
	and (sqlc.arg(origin)::text = '' or coalesce(a.origin, 'internal') = sqlc.arg(origin)::text)
	and (sqlc.arg(exposure)::text = '' or coalesce(nullif(i.exposure, ''), 'none') = sqlc.arg(exposure)::text)
	and (sqlc.arg(platform)::text = '' or coalesce(i.platform_id::text, 'none') = sqlc.arg(platform)::text)
	and (sqlc.arg(retired)::boolean or i.retired_at is null)
	and (sqlc.arg(q)::text = '' or position(sqlc.arg(q)::text in lower(concat_ws(' ', sv.name, ae.title, ae.ref, i.addresses::text, pf.name, d.version))) > 0)
order by (i.retired_at is not null), lower(ae.title) nulls last, e.ordinal desc, e.name, lower(sv.name)
limit sqlc.arg(max)::int;
