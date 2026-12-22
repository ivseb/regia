-- name: AdoptionProfiles :many
select p.id, p.name, v.definition from pipeline_profiles p
join pipeline_profile_versions v on v.tenant_id = p.tenant_id and v.profile_id = p.id and v.version = p.current_version
where v.definition ? 'adoption' order by lower(p.name);

-- name: ActiveIntegrationProfiles :many
select id, name, config ->> 'profile_id' as profile_id from integrations where kind = 'github' and active order by lower(name);

-- name: CountActiveIntegrations :one
select count(*) from integrations where kind = 'github' and active;

-- name: ApplicationAdoptionRepositories :many
select r.id, r.integration_id, r.full_name, r.default_branch,
  (r.application_element_id = sqlc.arg(application_id)::uuid and r.mapping_status = 'confirmed')::boolean as mapped,
  (r.suggested_element_id = sqlc.arg(application_id)::uuid and r.mapping_status = 'suggested')::boolean as suggested,
  r.archived
from connector_repositories r join integrations i on i.tenant_id = r.tenant_id and i.id = r.integration_id and i.active
where r.missing_since is null and r.mapping_status <> 'ignored'
  and ((r.application_element_id = sqlc.arg(application_id)::uuid and r.mapping_status = 'confirmed') or (r.suggested_element_id = sqlc.arg(application_id)::uuid and r.mapping_status = 'suggested'))
order by 5 desc, 6 desc, lower(r.full_name) limit 50;

-- name: SearchAdoptionRepositories :many
select r.id, r.integration_id, r.full_name, r.default_branch, false::boolean as mapped, false::boolean as suggested, r.archived
from connector_repositories r join integrations i on i.tenant_id = r.tenant_id and i.id = r.integration_id and i.active
where r.missing_since is null and r.mapping_status <> 'ignored' and r.full_name ilike '%' || sqlc.arg(pattern)::text || '%'
order by lower(r.full_name) limit 20;

-- name: AdoptionRepository :one
select r.id, r.integration_id, r.full_name, r.default_branch, false::boolean as mapped, false::boolean as suggested, r.archived, r.service_name
from connector_repositories r join integrations i on i.tenant_id = r.tenant_id and i.id = r.integration_id and i.active
where r.id = $1 and r.missing_since is null;

-- name: PipelineProfileName :one
select name from pipeline_profiles where id = $1;
