-- name: SourceLead :one
select coalesce(t.manager_id = sqlc.arg(member_id)::uuid and not t.archived, false)::boolean as lead
from ext_application a join elements e on (e.tenant_id, e.id) = (a.tenant_id, a.element_id)
left join org_units t on (t.tenant_id, t.id) = (a.tenant_id, a.owner_team_id)
where a.element_id = sqlc.arg(application_id)::uuid and e.deleted_at is null and a.joined_into is null;

-- name: ApplicationSources :many
select r.id::text as repository, r.full_name::text as name, r.default_branch::text as "default", coalesce(a.branch, '')::text as branch,
  coalesce(a.enabled, false)::boolean as enabled, coalesce(a.revision::text, '')::text as revision,
  (i.active and not r.archived and r.missing_since is null)::boolean as active, r.repository_role::text as role, r.documentation_checks::boolean as documentation_checks
from connector_repositories r join integrations i on (i.tenant_id, i.id) = (r.tenant_id, r.integration_id)
left join application_sources a on (a.tenant_id, a.repository_id, a.application_id) = (r.tenant_id, r.id, r.application_element_id)
where i.kind = 'github' and r.mapping_status = 'confirmed' and r.application_element_id = sqlc.arg(application_id)::uuid
union all
select ''::text, source::text, 'HEAD'::text, branch::text, enabled::boolean, revision::text, true::boolean, ''::text, false::boolean from application_sources
where application_id = sqlc.arg(application_id)::uuid and repository_id is null order by 2;

-- name: SourceCandidates :many
select r.id::text as repository, r.full_name::text as name, r.default_branch::text as "default", ''::text as branch, false::boolean as enabled,
  ''::text as revision, true::boolean as active, r.repository_role::text as role, r.documentation_checks::boolean as documentation_checks
from connector_repositories r join integrations i on (i.tenant_id, i.id) = (r.tenant_id, r.integration_id)
where i.kind = 'github' and i.active and r.mapping_status in ('none', 'suggested') and not r.archived and r.missing_since is null
  and strpos(lower(r.full_name), lower(sqlc.arg(search)::text)) > 0 order by lower(r.full_name), r.id limit 31;

-- name: LockSourceRepository :one
select r.full_name, i.id::text as integration_id, r.mapping_status, coalesce(r.application_element_id::text, '')::text as mapped_to,
  (i.active and not r.archived and r.missing_since is null)::boolean as active
from connector_repositories r join integrations i on (i.tenant_id, i.id) = (r.tenant_id, r.integration_id)
where r.id = $1 and i.kind = 'github' for update of r;

-- name: SourceEnabled :one
select exists(select from application_sources where application_id = sqlc.arg(application_id)::uuid and source = sqlc.arg(source)::text and enabled);

-- name: LockSource :one
select revision::text as revision, application_id::text as owner, enabled from application_sources where source = $1 for update;

-- name: DeleteSource :exec
delete from application_sources where source = $1;

-- name: InsertSource :execrows
insert into application_sources (application_id, source, repository_id, branch, enabled)
values (sqlc.arg(application_id)::uuid, sqlc.arg(source)::text, nullif(sqlc.arg(repository_id)::text, '')::uuid, sqlc.arg(branch)::text, sqlc.arg(enabled)::boolean) on conflict do nothing;

-- name: UpdateSource :exec
update application_sources set enabled = $2, branch = $3, revision = gen_random_uuid() where source = $1;

-- name: DropDiscoveryConsent :exec
update discovery_config set repositories = array(select x from unnest(repositories) x where lower(x) <> lower(sqlc.arg(source)::text))
where exists(select from unnest(repositories) x where lower(x) = lower(sqlc.arg(source)::text));
