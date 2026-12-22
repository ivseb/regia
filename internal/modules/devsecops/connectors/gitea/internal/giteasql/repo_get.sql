-- name: RepoForUpdate :many
select r.id, r.external_id, r.full_name, r.name, r.default_branch, r.html_url, r.description, r.archived, r.private,
  (r.missing_since is not null)::bool as missing, r.mapping_status,
  a.id as app_id, a.ref as app_ref, a.title as app_title, coalesce(xa.code, '') as app_code,
  g.id as suggested_id, g.ref as suggested_ref, g.title as suggested_title, coalesce(xg.code, '') as suggested_code,
  r.suggestion_score, r.suggestion_reason,
  r.service_name, r.last_synced_at, r.last_error, r.confirmed_at, r.cursors
from connector_repositories r
left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
where r.integration_id = sqlc.arg(integration_id) and r.id = sqlc.arg(id)
for update of r;

-- name: RepoByID :many
select r.id, r.external_id, r.full_name, r.name, r.default_branch, r.html_url, r.description, r.archived, r.private,
  (r.missing_since is not null)::bool as missing, r.mapping_status,
  a.id as app_id, a.ref as app_ref, a.title as app_title, coalesce(xa.code, '') as app_code,
  g.id as suggested_id, g.ref as suggested_ref, g.title as suggested_title, coalesce(xg.code, '') as suggested_code,
  r.suggestion_score, r.suggestion_reason,
  r.service_name, r.last_synced_at, r.last_error, r.confirmed_at, r.cursors
from connector_repositories r
left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
where r.id = sqlc.arg(id) and (sqlc.narg(integration_id)::uuid is null or r.integration_id = sqlc.narg(integration_id)::uuid);
