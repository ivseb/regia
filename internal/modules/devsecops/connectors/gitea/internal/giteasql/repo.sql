-- name: UpsertRepo :one
insert into connector_repositories (tenant_id, id, integration_id, external_id, full_name, name, default_branch, html_url,
  description, archived, private, service_name)
values (app_tenant(), sqlc.arg(id), sqlc.arg(integration_id), sqlc.arg(external_id), sqlc.arg(full_name), sqlc.arg(name), sqlc.arg(default_branch),
  sqlc.arg(html_url), sqlc.arg(description), sqlc.arg(archived), sqlc.arg(private), sqlc.arg(service_name))
on conflict (tenant_id, integration_id, external_id) do update set full_name = excluded.full_name, name = excluded.name,
  default_branch = excluded.default_branch, html_url = excluded.html_url, description = excluded.description,
  archived = excluded.archived, private = excluded.private, missing_since = null, updated_at = now()
returning (xmax = 0)::bool as inserted;

-- name: MarkReposMissing :execrows
update connector_repositories set missing_since = now(), updated_at = now()
where integration_id = sqlc.arg(integration_id) and missing_since is null and not (external_id = any(sqlc.arg(found)::text[]));

-- name: Applications :many
select e.id, e.ref, e.title, coalesce(a.code, '') as code
from elements e
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.deleted_at is null;

-- name: PendingRepos :many
select id, name from connector_repositories
where integration_id = $1 and mapping_status in ('none', 'suggested') and missing_since is null;

-- name: ClearSuggestion :exec
update connector_repositories set mapping_status = 'none', suggested_element_id = null,
  suggestion_score = null, suggestion_reason = null where id = $1;

-- name: SetSuggestion :exec
update connector_repositories set mapping_status = 'suggested', suggested_element_id = sqlc.arg(suggested), suggestion_score = sqlc.arg(score),
  suggestion_reason = sqlc.arg(reason) where id = sqlc.arg(id);

-- name: ApplicationExists :one
select exists (select 1 from ext_application a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
  where a.element_id = $1 and e.deleted_at is null);

-- name: ServiceNameOwner :one
select full_name from connector_repositories where mapping_status = 'confirmed' and lower(service_name) = sqlc.arg(service_name) and id <> sqlc.arg(id) limit 1;

-- name: ConfirmRepo :exec
update connector_repositories set mapping_status = 'confirmed', application_element_id = sqlc.arg(application)::uuid, service_name = sqlc.arg(service_name),
  confirmed_by = sqlc.narg(confirmed_by), confirmed_at = now(), updated_at = now() where id = sqlc.arg(id);

-- name: IgnoreRepo :exec
update connector_repositories set mapping_status = 'ignored', application_element_id = null,
  updated_at = now() where id = $1;

-- name: ResetRepo :exec
update connector_repositories set mapping_status = 'none', application_element_id = null, service_name = sqlc.arg(service_name),
  confirmed_by = null, confirmed_at = null, updated_at = now() where id = sqlc.arg(id);

-- name: SuggestedApplication :one
select suggested_element_id from connector_repositories where id = $1 and integration_id = $2 and mapping_status = 'suggested';

-- name: SetRepoError :exec
update connector_repositories set last_error = sqlc.arg(last_error), updated_at = now() where id = sqlc.arg(id);

-- name: SaveRepoCursors :exec
update connector_repositories set cursors = sqlc.arg(cursors), last_synced_at = now(), last_error = null, updated_at = now()
where id = sqlc.arg(id);

-- name: RenovateTarget :one
select r.integration_id::text as integration_id, r.full_name, coalesce(nullif(r.default_branch, ''), 'main')::text as branch from connector_repositories r
join integrations i on i.tenant_id = r.tenant_id and i.id = r.integration_id and i.active and i.kind = 'gitea'
where lower(r.full_name) = lower($1) and r.missing_since is null and not r.archived limit 1;
