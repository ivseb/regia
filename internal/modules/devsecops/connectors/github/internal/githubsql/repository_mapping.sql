-- name: ListApplicationRefs :many
select e.id, e.ref::text as ref, e.title, coalesce(a.code, '') as code
from elements e
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.deleted_at is null;

-- name: UpsertRepository :one
insert into connector_repositories (tenant_id, id, integration_id, external_id, full_name, name, default_branch, html_url,
  description, archived, private, service_name)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
on conflict (tenant_id, integration_id, external_id) do update set full_name = excluded.full_name, name = excluded.name,
  default_branch = excluded.default_branch, html_url = excluded.html_url, description = excluded.description,
  archived = excluded.archived, private = excluded.private, missing_since = null, updated_at = now()
returning (xmax = 0)::boolean as inserted;

-- name: MarkRepositoriesMissing :execrows
update connector_repositories set missing_since = now(), updated_at = now()
where integration_id = $1 and missing_since is null and not (external_id = any(sqlc.arg(external_ids)::text[]));

-- name: PendingSuggestions :many
select id, name from connector_repositories
where integration_id = $1 and mapping_status in ('none', 'suggested') and missing_since is null;

-- name: ClearSuggestion :exec
update connector_repositories set mapping_status = 'none', suggested_element_id = null,
  suggestion_score = null, suggestion_reason = null where id = $1;

-- name: SetSuggestion :exec
update connector_repositories set mapping_status = 'suggested', suggested_element_id = $2,
  suggestion_score = $3, suggestion_reason = $4 where id = $1;

-- name: ApplicationExists :one
select exists (select 1 from ext_application a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
  where a.element_id = $1 and e.deleted_at is null);

-- name: DuplicateServiceName :one
select full_name from connector_repositories
where mapping_status = 'confirmed' and lower(service_name) = sqlc.arg(service_name)::text and id <> sqlc.arg(id)::uuid limit 1;

-- name: ConfirmRepositoryMapping :exec
update connector_repositories set mapping_status = 'confirmed', application_element_id = $2, service_name = $3,
  confirmed_by = $4, confirmed_at = now(), updated_at = now() where id = $1;

-- name: IgnoreRepositoryMapping :exec
update connector_repositories set mapping_status = 'ignored', application_element_id = null,
  updated_at = now() where id = $1;

-- name: ResetRepositoryMapping :exec
update connector_repositories set mapping_status = 'none', application_element_id = null, service_name = $2,
  confirmed_by = null, confirmed_at = null, updated_at = now() where id = $1;

-- name: SuggestedElement :one
select suggested_element_id from connector_repositories where id = $1 and integration_id = $2 and mapping_status = 'suggested';
