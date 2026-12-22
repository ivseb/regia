-- name: Projects :many
select r.id, r.external_id, r.name, (r.missing_since is not null)::bool as missing, r.mapping_status,
  a.id as app_id, a.ref as app_key, a.title as app_name, coalesce(xa.code, '') as app_code,
  g.id as sug_id, g.ref as sug_key, g.title as sug_name, coalesce(xg.code, '') as sug_code, r.suggestion_score, r.suggestion_reason,
  q.gate_status, q.analysis_at, r.last_synced_at, r.last_error, r.confirmed_at
from connector_repositories r
left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
left join code_quality q on q.tenant_id = r.tenant_id and q.repository_id = r.id
where r.integration_id = $1
order by r.missing_since is not null, case r.mapping_status when 'suggested' then 0 when 'none' then 1 when 'confirmed' then 2 else 3 end, lower(r.name), r.external_id;

-- name: ProjectForUpdate :many
select r.id, r.external_id, r.name, (r.missing_since is not null)::bool as missing, r.mapping_status,
  a.id as app_id, a.ref as app_key, a.title as app_name, coalesce(xa.code, '') as app_code,
  g.id as sug_id, g.ref as sug_key, g.title as sug_name, coalesce(xg.code, '') as sug_code, r.suggestion_score, r.suggestion_reason,
  q.gate_status, q.analysis_at, r.last_synced_at, r.last_error, r.confirmed_at
from connector_repositories r
left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
left join code_quality q on q.tenant_id = r.tenant_id and q.repository_id = r.id
where r.integration_id = $1 and r.id = $2 for update of r;

-- name: ProjectByID :many
select r.id, r.external_id, r.name, (r.missing_since is not null)::bool as missing, r.mapping_status,
  a.id as app_id, a.ref as app_key, a.title as app_name, coalesce(xa.code, '') as app_code,
  g.id as sug_id, g.ref as sug_key, g.title as sug_name, coalesce(xg.code, '') as sug_code, r.suggestion_score, r.suggestion_reason,
  q.gate_status, q.analysis_at, r.last_synced_at, r.last_error, r.confirmed_at
from connector_repositories r
left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
left join code_quality q on q.tenant_id = r.tenant_id and q.repository_id = r.id
where r.id = $1;

-- name: UpsertProject :one
insert into connector_repositories (tenant_id, id, integration_id, external_id, full_name, name, default_branch, html_url, description, service_name)
values (app_tenant(), sqlc.arg(id), sqlc.arg(integration_id), sqlc.arg(external_id), sqlc.arg(external_id), sqlc.arg(name), '', sqlc.arg(html_url), 'project', sqlc.arg(service_name))
on conflict (tenant_id, integration_id, external_id) do update set name = excluded.name, html_url = excluded.html_url,
  missing_since = null, updated_at = now()
returning (xmax = 0) as inserted;

-- name: MarkProjectsMissing :execrows
update connector_repositories set missing_since = now(), updated_at = now()
where integration_id = sqlc.arg(integration_id) and missing_since is null and not (external_id = any(sqlc.arg(keys)::text[]));

-- name: PendingProjects :many
select id, external_id, name from connector_repositories
where integration_id = $1 and mapping_status in ('none', 'suggested') and missing_since is null;

-- name: ClearSuggestion :exec
update connector_repositories set mapping_status = 'none', suggested_element_id = null,
  suggestion_score = null, suggestion_reason = null where id = $1;

-- name: SetSuggestion :exec
update connector_repositories set mapping_status = 'suggested', suggested_element_id = sqlc.arg(element_id),
  suggestion_score = sqlc.arg(score), suggestion_reason = sqlc.arg(reason) where id = sqlc.arg(id);

-- name: ApplicationExists :one
select exists (select 1 from ext_application a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
  where a.element_id = $1 and e.deleted_at is null);

-- name: ConfirmProject :exec
update connector_repositories set mapping_status = 'confirmed', application_element_id = sqlc.arg(application_id),
  confirmed_by = sqlc.arg(confirmed_by), confirmed_at = now(), updated_at = now() where id = sqlc.arg(id);

-- name: ResetProject :exec
update connector_repositories set mapping_status = sqlc.arg(status), application_element_id = null,
  confirmed_by = null, confirmed_at = null, updated_at = now() where id = sqlc.arg(id);

-- name: BringSyncNow :exec
update connector_sync_state set next_run_at = least(next_run_at, now()) where integration_id = $1;

-- name: SuggestedElement :one
select suggested_element_id from connector_repositories
where id = $1 and integration_id = $2 and mapping_status = 'suggested';

-- name: ConfirmedTargets :many
select id, external_id from connector_repositories
where integration_id = $1 and mapping_status = 'confirmed' and missing_since is null order by external_id;

-- name: RecordProjectError :exec
update connector_repositories set last_error = sqlc.arg(last_error), updated_at = now() where id = sqlc.arg(id);

-- name: MarkProjectSynced :exec
update connector_repositories set last_synced_at = now(), last_error = null, updated_at = now() where id = $1;
