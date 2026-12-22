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
select service_id, (retired_at is not null)::boolean as retired from installations where id::text = sqlc.arg(id)::text for update;

-- Gli argomenti assenti non cambiano la riga: l'indirizzo vuoto lo svuota, quello nullo lo lascia com'è.
-- name: InstallationDetailsUpdate :exec
update installations set url = case when sqlc.narg(url)::text is null then url else nullif(sqlc.narg(url)::text, '') end,
	exposure = coalesce(sqlc.narg(exposure)::text, exposure), note = coalesce(sqlc.narg(note)::text, note), updated_at = now() where id::text = sqlc.arg(id)::text;

-- name: InstallationRetire :exec
update installations set retired_at = sqlc.arg(retired_at), retired_by = sqlc.narg(retired_by), retired_note = sqlc.arg(retired_note), updated_at = now() where id::text = sqlc.arg(id)::text;

-- name: InstallationRestore :exec
update installations set retired_at = null, retired_by = null, retired_note = '', updated_at = now() where id::text = sqlc.arg(id)::text;

-- name: InstallationServiceName :one
select name from services where (id::text = sqlc.arg(service)::text or lower(name) = lower(sqlc.arg(service)::text)) and archived_at is null
  and not exists (select 1 from elements ap where ap.tenant_id = services.tenant_id and ap.id = services.application_element_id and ap.confidential_root_id is not null and not conf_viewer_ok(ap.confidential_root_id));
