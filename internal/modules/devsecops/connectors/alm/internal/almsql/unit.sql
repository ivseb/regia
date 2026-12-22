-- name: Units :many
select r.id, r.description, r.name, r.full_name, (r.missing_since is not null)::bool as missing, r.mapping_status,
  a.id as app_id, a.ref as app_ref, a.title as app_title, coalesce(xa.code, '') as app_code,
  g.id as suggested_id, g.ref as suggested_ref, g.title as suggested_title, coalesce(xg.code, '') as suggested_code,
  r.suggestion_score, r.suggestion_reason,
  (select count(*) from test_sets x where x.repository_id = r.id) as test_sets,
  r.last_synced_at, r.confirmed_at
from connector_repositories r
left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
where r.integration_id = $1
order by r.missing_since is not null, case r.mapping_status when 'suggested' then 0 when 'none' then 1 when 'confirmed' then 2 else 3 end, lower(r.full_name);

-- name: UnitForUpdate :many
select r.id, r.description, r.name, r.full_name, (r.missing_since is not null)::bool as missing, r.mapping_status,
  a.id as app_id, a.ref as app_ref, a.title as app_title, coalesce(xa.code, '') as app_code,
  g.id as suggested_id, g.ref as suggested_ref, g.title as suggested_title, coalesce(xg.code, '') as suggested_code,
  r.suggestion_score, r.suggestion_reason,
  (select count(*) from test_sets x where x.repository_id = r.id) as test_sets,
  r.last_synced_at, r.confirmed_at
from connector_repositories r
left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
where r.integration_id = sqlc.arg(integration_id) and r.id = sqlc.arg(id)
for update of r;

-- name: UnitByID :many
select r.id, r.description, r.name, r.full_name, (r.missing_since is not null)::bool as missing, r.mapping_status,
  a.id as app_id, a.ref as app_ref, a.title as app_title, coalesce(xa.code, '') as app_code,
  g.id as suggested_id, g.ref as suggested_ref, g.title as suggested_title, coalesce(xg.code, '') as suggested_code,
  r.suggestion_score, r.suggestion_reason,
  (select count(*) from test_sets x where x.repository_id = r.id) as test_sets,
  r.last_synced_at, r.confirmed_at
from connector_repositories r
left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
where r.id = $1;

-- name: UpsertUnit :one
insert into connector_repositories (tenant_id, id, integration_id, external_id, full_name, name, default_branch, html_url, description, service_name)
values (app_tenant(), sqlc.arg(id), sqlc.arg(integration_id), sqlc.arg(external_id), sqlc.arg(full_name), sqlc.arg(name), '', '', sqlc.arg(kind), sqlc.arg(service_name))
on conflict (tenant_id, integration_id, external_id) do update set full_name = excluded.full_name, name = excluded.name,
  missing_since = null, updated_at = now()
returning (xmax = 0)::bool as inserted;

-- name: UnitMappings :many
select external_id, id::text as id, case when mapping_status = 'confirmed' then application_element_id::text end as app
from connector_repositories where integration_id = $1;

-- name: MarkUnitsMissing :execrows
update connector_repositories set missing_since = now(), updated_at = now()
where integration_id = sqlc.arg(integration_id) and missing_since is null and not (external_id = any(sqlc.arg(found)::text[]));

-- name: Applications :many
select e.id, e.ref, e.title, coalesce(a.code, '') as code
from elements e
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.deleted_at is null;

-- name: PendingUnits :many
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

-- name: ConfirmUnit :exec
update connector_repositories set mapping_status = 'confirmed', application_element_id = sqlc.arg(application)::uuid, confirmed_by = sqlc.narg(confirmed_by),
  confirmed_at = now(), updated_at = now() where id = sqlc.arg(id);

-- name: ResetUnit :exec
update connector_repositories set mapping_status = sqlc.arg(status), application_element_id = null,
  confirmed_by = null, confirmed_at = null, updated_at = now() where id = sqlc.arg(id);

-- name: SetUnitSetsApplication :exec
update test_sets set application_element_id = sqlc.narg(application), updated_at = now() where repository_id = sqlc.arg(repository_id)::uuid;

-- name: SuggestedApplication :one
select suggested_element_id from connector_repositories where id = $1 and integration_id = $2 and mapping_status = 'suggested';
