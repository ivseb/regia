-- name: ReleaseRowOf :one
select r.id::text, r.service_id::text as service_id, r.version, coalesce(en.name, '')::text as environment, coalesce(sv.application_element_id::text, '')::text as application_id,
	r.change_id, coalesce(en.is_production, false)::boolean as production, (r.withdrawn_reason is not null)::boolean as voided, (r.manual_at is not null)::boolean as manual
from releases r join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
left join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
where r.id = sqlc.arg(id)::uuid or r.id = (select p.release_id from release_plans p where p.id = sqlc.arg(id)::uuid)
order by (r.id = sqlc.arg(id)::uuid) desc limit 1;

-- name: ReleaseInAsset :one
select exists (select 1 from release_plans where release_id = sqlc.arg(release_id)::uuid and asset_release_id is not null);

-- name: ChangeNumberOf :one
select number from changes where id = $1;

-- name: SetReleaseChange :exec
update releases set change_id = sqlc.arg(change_id)::uuid, change_number = sqlc.arg(change_number)::text where id = sqlc.arg(id);

-- name: SetReleaseDeploymentsChange :exec
update deployments d set change_id = sqlc.arg(change_id)::uuid from releases r
where r.id = sqlc.arg(release_id)::uuid and d.tenant_id = r.tenant_id and d.service_id = r.service_id and lower(d.version) = lower(r.version)
  and (r.environment_id is null or r.environment_id = d.environment_id);

-- name: SetReleasePlansChange :exec
update release_plans set change_id = sqlc.arg(change_id)::uuid, updated_at = now() where release_id = sqlc.arg(release_id)::uuid;

-- name: WithdrawRelease :exec
update releases set withdrawn_at = now(), withdrawn_by = sqlc.narg(withdrawn_by)::uuid, withdrawn_reason = sqlc.arg(reason)::text where id = sqlc.arg(id);

-- name: DeleteReleaseDeployments :exec
delete from deployments where release_id = sqlc.arg(release_id)::uuid and source = 'release';

-- name: ReopenReleasePlan :one
update release_plans set status = 'planned', release_id = null, attached_at = null, updated_at = now()
where release_id = sqlc.arg(release_id)::uuid returning id::text;

-- name: ServiceIDByName :one
select id::text from services where lower(name) = lower($1::text);

-- name: ServiceReleaseURLs :many
select id::text, release_url from releases where service_id = $1 and release_url is not null and release_url <> '';

-- name: DeleteReleasesDeployments :exec
delete from deployments where source = 'release' and release_id::text = any(sqlc.arg(ids)::text[]);

-- name: DeleteReleases :exec
delete from releases where id::text = any(sqlc.arg(ids)::text[]);

-- name: ScopeDependencies :many
select distinct a.ref as source, b.id::text as target_id, b.ref as target, coalesce(o.name, '')::text as state, coalesce(o.category = 'done', false)::boolean as done
from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'depends_on'
join elements a on a.tenant_id = r.tenant_id and a.id = r.source_id
join elements b on b.tenant_id = r.tenant_id and b.id = r.target_id
left join options o on o.tenant_id = b.tenant_id and o.id = b.state_id
where r.source_id = any(sqlc.arg(ids)::uuid[]) and b.deleted_at is null and b.ref is not null and a.ref is not null
order by 1, 3, 2;
