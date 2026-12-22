-- name: Services :many
select r.id, r.external_id, r.name, r.description, r.html_url, (r.missing_since is not null)::bool as missing, r.mapping_status,
  a.id as app_id, a.ref as app_key, a.title as app_name, coalesce(xa.code, '') as app_code,
  g.id as sug_id, g.ref as sug_key, g.title as sug_name, coalesce(xg.code, '') as sug_code, r.suggestion_score, r.suggestion_reason,
  (select count(*) from servicenow_incidents x where x.repository_id = r.id) as incidents,
  (select count(*) from servicenow_changes x where x.repository_id = r.id) as changes,
  r.last_synced_at, r.last_error, r.confirmed_at, r.cursors
from connector_repositories r
left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
where r.integration_id = $1
order by r.missing_since is not null, case r.mapping_status when 'suggested' then 0 when 'none' then 1 when 'confirmed' then 2 else 3 end, lower(r.name);

-- name: ServiceForUpdate :many
select r.id, r.external_id, r.name, r.description, r.html_url, (r.missing_since is not null)::bool as missing, r.mapping_status,
  a.id as app_id, a.ref as app_key, a.title as app_name, coalesce(xa.code, '') as app_code,
  g.id as sug_id, g.ref as sug_key, g.title as sug_name, coalesce(xg.code, '') as sug_code, r.suggestion_score, r.suggestion_reason,
  (select count(*) from servicenow_incidents x where x.repository_id = r.id) as incidents,
  (select count(*) from servicenow_changes x where x.repository_id = r.id) as changes,
  r.last_synced_at, r.last_error, r.confirmed_at, r.cursors
from connector_repositories r
left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
where r.integration_id = $1 and r.id = $2 for update of r;

-- name: ServiceByID :many
select r.id, r.external_id, r.name, r.description, r.html_url, (r.missing_since is not null)::bool as missing, r.mapping_status,
  a.id as app_id, a.ref as app_key, a.title as app_name, coalesce(xa.code, '') as app_code,
  g.id as sug_id, g.ref as sug_key, g.title as sug_name, coalesce(xg.code, '') as sug_code, r.suggestion_score, r.suggestion_reason,
  (select count(*) from servicenow_incidents x where x.repository_id = r.id) as incidents,
  (select count(*) from servicenow_changes x where x.repository_id = r.id) as changes,
  r.last_synced_at, r.last_error, r.confirmed_at, r.cursors
from connector_repositories r
left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
where r.id = $1;

-- name: MappedServices :many
select r.id, r.external_id, r.name, r.description, r.html_url, (r.missing_since is not null)::bool as missing, r.mapping_status,
  a.id as app_id, a.ref as app_key, a.title as app_name, coalesce(xa.code, '') as app_code,
  g.id as sug_id, g.ref as sug_key, g.title as sug_name, coalesce(xg.code, '') as sug_code, r.suggestion_score, r.suggestion_reason,
  (select count(*) from servicenow_incidents x where x.repository_id = r.id) as incidents,
  (select count(*) from servicenow_changes x where x.repository_id = r.id) as changes,
  r.last_synced_at, r.last_error, r.confirmed_at, r.cursors
from connector_repositories r
left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
where r.integration_id = $1 and r.mapping_status = 'confirmed' and r.missing_since is null
  and r.application_element_id is not null
order by lower(r.name);
