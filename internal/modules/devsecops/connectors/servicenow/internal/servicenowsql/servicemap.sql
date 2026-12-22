-- name: UpsertService :one
insert into connector_repositories (tenant_id, id, integration_id, external_id, full_name, name, default_branch, html_url,
  description, service_name, cursors)
values (app_tenant(), sqlc.arg(id), sqlc.arg(integration_id), sqlc.arg(external_id), sqlc.arg(name), sqlc.arg(name), '', sqlc.arg(html_url),
  sqlc.arg(description), sqlc.arg(service_name), jsonb_build_object('code', sqlc.arg(code)::text))
on conflict (tenant_id, integration_id, external_id) do update set full_name = excluded.full_name, name = excluded.name,
  html_url = excluded.html_url, description = excluded.description, missing_since = null, updated_at = now(),
  cursors = connector_repositories.cursors || jsonb_build_object('code', sqlc.arg(code)::text)
returning (xmax = 0) as inserted;

-- name: MarkServicesMissing :execrows
update connector_repositories set missing_since = now(), updated_at = now()
where integration_id = sqlc.arg(integration_id) and missing_since is null and not (external_id = any(sqlc.arg(ids)::text[]));

-- name: PendingServices :many
select id, name, coalesce(cursors->>'code', '')::text as code from connector_repositories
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

-- name: ConfirmService :exec
update connector_repositories set mapping_status = 'confirmed', application_element_id = sqlc.arg(application_id),
  confirmed_by = sqlc.arg(confirmed_by), confirmed_at = now(), updated_at = now() where id = sqlc.arg(id);

-- name: ResetService :exec
update connector_repositories set mapping_status = sqlc.arg(status), application_element_id = null,
  confirmed_by = null, confirmed_at = null, updated_at = now() where id = sqlc.arg(id);

-- name: SetIncidentsApplication :exec
update servicenow_incidents set application_element_id = sqlc.arg(application_id), updated_at = now() where repository_id = sqlc.arg(repository_id);

-- name: SetChangesApplication :exec
update servicenow_changes set application_element_id = sqlc.arg(application_id), updated_at = now() where repository_id = sqlc.arg(repository_id);

-- name: SuggestedElement :one
select suggested_element_id from connector_repositories
where id = $1 and integration_id = $2 and mapping_status = 'suggested';

-- name: RecordServiceError :exec
update connector_repositories set last_error = sqlc.arg(last_error), updated_at = now() where id = sqlc.arg(id);

-- name: SaveIncidentsCursor :exec
update connector_repositories set cursors = cursors || jsonb_build_object('incidents', sqlc.arg(cursor)::text),
  last_synced_at = now(), last_error = null where id = sqlc.arg(id);

-- name: SaveChangesCursor :exec
update connector_repositories set cursors = cursors || jsonb_build_object('changes', sqlc.arg(cursor)::text),
  last_synced_at = now(), last_error = null where id = sqlc.arg(id);
