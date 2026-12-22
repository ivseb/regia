-- name: UpsertProject :one
insert into connector_repositories (tenant_id, id, integration_id, external_id, full_name, name, default_branch, html_url,
  description, archived, private, service_name)
values (app_tenant(), sqlc.arg(id), sqlc.arg(integration_id), sqlc.arg(external_id), sqlc.arg(full_name), sqlc.arg(name), sqlc.arg(default_branch),
  sqlc.arg(html_url), sqlc.arg(description), sqlc.arg(archived), sqlc.arg(private), sqlc.arg(service_name))
on conflict (tenant_id, integration_id, external_id) do update set full_name = excluded.full_name, name = excluded.name,
  default_branch = excluded.default_branch, html_url = excluded.html_url, description = excluded.description,
  archived = excluded.archived, private = excluded.private, missing_since = null, updated_at = now()
returning (xmax = 0) as inserted;

-- name: MarkProjectsMissing :execrows
update connector_repositories set missing_since = now(), updated_at = now()
where integration_id = sqlc.arg(integration_id) and missing_since is null and not (external_id = any(sqlc.arg(ids)::text[]));

-- name: PendingProjects :many
select id, name from connector_repositories
where integration_id = $1 and mapping_status in ('none', 'suggested') and missing_since is null;

-- name: ClearSuggestion :exec
update connector_repositories set mapping_status = 'none', suggested_element_id = null,
  suggestion_score = null, suggestion_reason = null where id = $1;

-- name: SetSuggestion :exec
update connector_repositories set mapping_status = 'suggested', suggested_element_id = sqlc.arg(element_id),
  suggestion_score = sqlc.arg(score), suggestion_reason = sqlc.arg(reason) where id = sqlc.arg(id);

-- name: CatalogApplications :many
select e.id, e.ref, e.title, coalesce(a.code, '') as code
from elements e
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.deleted_at is null;

-- name: ApplicationExists :one
select exists (select 1 from ext_application a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
  where a.element_id = $1 and e.deleted_at is null);

-- name: DuplicateServiceOwner :one
select full_name from connector_repositories
where mapping_status = 'confirmed' and lower(service_name) = sqlc.arg(service_name) and id <> sqlc.arg(id) limit 1;

-- name: ConfirmProject :exec
update connector_repositories set mapping_status = 'confirmed', application_element_id = sqlc.arg(application_id), service_name = sqlc.arg(service_name),
  confirmed_by = sqlc.arg(confirmed_by), confirmed_at = now(), updated_at = now() where id = sqlc.arg(id);

-- name: IgnoreProject :exec
update connector_repositories set mapping_status = 'ignored', application_element_id = null,
  updated_at = now() where id = $1;

-- name: UnmapProject :exec
update connector_repositories set mapping_status = 'none', application_element_id = null, service_name = sqlc.arg(service_name),
  confirmed_by = null, confirmed_at = null, updated_at = now() where id = sqlc.arg(id);

-- name: SuggestedElement :one
select suggested_element_id from connector_repositories
where id = $1 and integration_id = $2 and mapping_status = 'suggested';

-- name: ConfirmedProjectByExternal :one
select id from connector_repositories where integration_id = $1 and external_id = $2 and mapping_status = 'confirmed';

-- name: RecordProjectError :exec
update connector_repositories set last_error = sqlc.arg(last_error), updated_at = now() where id = sqlc.arg(id);

-- name: SaveProjectCursors :exec
update connector_repositories set cursors = sqlc.arg(cursors), last_synced_at = now(), last_error = null, updated_at = now()
where id = sqlc.arg(id);
