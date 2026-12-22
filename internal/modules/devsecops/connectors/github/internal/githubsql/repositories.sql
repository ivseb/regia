-- name: ListRepositories :many
select r.id, r.external_id, r.full_name, r.name, r.default_branch, r.html_url, r.description, r.archived, r.private,
  (r.missing_since is not null)::boolean as missing, r.mapping_status,
  a.id as app_id, a.ref as app_key, a.title as app_name, coalesce(xa.code, '') as app_code,
  g.id as suggested_id, g.ref as suggested_key, g.title as suggested_name, coalesce(xg.code, '') as suggested_code, r.suggestion_score, r.suggestion_reason,
  r.service_name, r.last_synced_at, r.last_error, r.confirmed_at, r.cursors, r.repository_role, r.documentation_checks
from connector_repositories r
left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
where r.integration_id = $1
order by r.missing_since is not null, case r.mapping_status when 'suggested' then 0 when 'none' then 1 when 'confirmed' then 2 else 3 end, lower(r.full_name);

-- name: ListLiveRepositories :many
select r.id, r.external_id, r.full_name, r.name, r.default_branch, r.html_url, r.description, r.archived, r.private,
  (r.missing_since is not null)::boolean as missing, r.mapping_status,
  a.id as app_id, a.ref as app_key, a.title as app_name, coalesce(xa.code, '') as app_code,
  g.id as suggested_id, g.ref as suggested_key, g.title as suggested_name, coalesce(xg.code, '') as suggested_code, r.suggestion_score, r.suggestion_reason,
  r.service_name, r.last_synced_at, r.last_error, r.confirmed_at, r.cursors, r.repository_role, r.documentation_checks
from connector_repositories r
left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
where r.integration_id = $1 and r.missing_since is null;

-- name: ListConfirmedRepositories :many
select r.id, r.external_id, r.full_name, r.name, r.default_branch, r.html_url, r.description, r.archived, r.private,
  (r.missing_since is not null)::boolean as missing, r.mapping_status,
  a.id as app_id, a.ref as app_key, a.title as app_name, coalesce(xa.code, '') as app_code,
  g.id as suggested_id, g.ref as suggested_key, g.title as suggested_name, coalesce(xg.code, '') as suggested_code, r.suggestion_score, r.suggestion_reason,
  r.service_name, r.last_synced_at, r.last_error, r.confirmed_at, r.cursors, r.repository_role, r.documentation_checks
from connector_repositories r
left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
where r.integration_id = $1 and r.mapping_status = 'confirmed' and r.missing_since is null
order by lower(r.full_name);

-- name: LockRepository :many
select r.id, r.external_id, r.full_name, r.name, r.default_branch, r.html_url, r.description, r.archived, r.private,
  (r.missing_since is not null)::boolean as missing, r.mapping_status,
  a.id as app_id, a.ref as app_key, a.title as app_name, coalesce(xa.code, '') as app_code,
  g.id as suggested_id, g.ref as suggested_key, g.title as suggested_name, coalesce(xg.code, '') as suggested_code, r.suggestion_score, r.suggestion_reason,
  r.service_name, r.last_synced_at, r.last_error, r.confirmed_at, r.cursors, r.repository_role, r.documentation_checks
from connector_repositories r
left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
where r.integration_id = sqlc.arg(integration_id)::uuid and r.id = sqlc.arg(id)::uuid for update of r;

-- name: RepositoryByID :many
select r.id, r.external_id, r.full_name, r.name, r.default_branch, r.html_url, r.description, r.archived, r.private,
  (r.missing_since is not null)::boolean as missing, r.mapping_status,
  a.id as app_id, a.ref as app_key, a.title as app_name, coalesce(xa.code, '') as app_code,
  g.id as suggested_id, g.ref as suggested_key, g.title as suggested_name, coalesce(xg.code, '') as suggested_code, r.suggestion_score, r.suggestion_reason,
  r.service_name, r.last_synced_at, r.last_error, r.confirmed_at, r.cursors, r.repository_role, r.documentation_checks
from connector_repositories r
left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
where r.id = $1;

-- name: TagCandidateRepositories :many
select id, full_name from connector_repositories
where integration_id = $1 and missing_since is null and mapping_status <> 'ignored' and not archived
  and repository_role in ('application', 'library', 'infrastructure')
order by mapping_status = 'confirmed' desc, lower(full_name);
