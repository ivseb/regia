-- name: PlanDuplicate :one
select exists (select 1 from release_plans where status = 'planned' and lower(version) = lower(sqlc.arg(version)::text)
  and coalesce(environment, '') = sqlc.arg(environment)::text and coalesce(application_id::text, '') = sqlc.arg(application)::text
  and coalesce(space_id::text, '') = sqlc.arg(space)::text and coalesce(service_id::text, '') = sqlc.arg(service)::text);

-- name: InsertReleasePlan :exec
insert into release_plans (tenant_id, id, version, application_id, space_id, service_id, environment, change_id, planned_for, note, created_by, asset_release_id, window_start, window_end)
values (app_tenant(), sqlc.arg(id), sqlc.arg(version), sqlc.narg(application_id), sqlc.narg(space_id), sqlc.narg(service_id), sqlc.arg(environment),
  sqlc.narg(change_id), sqlc.narg(planned_for)::text::date, sqlc.arg(note), sqlc.narg(created_by), sqlc.narg(asset_release_id),
  sqlc.narg(window_start), sqlc.narg(window_end));

-- name: DeclaredRelease :one
select r.id from release_plans p
join releases r on r.tenant_id = p.tenant_id and lower(r.version) = lower(p.version)
join application_release_services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
left join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
where p.id = $1 and p.status = 'planned' and (r.environment_id is null or lower(en.name) = p.environment)
  and (r.service_id = p.service_id or (p.service_id is null and sv.application_element_id = p.application_id)
       or (p.asset_release_id is null and r.change_id = p.change_id))
  and not exists (select 1 from release_plans p2 where p2.release_id = r.id)
order by (r.environment_id is not null) desc, r.released_at desc limit 1;

-- name: PlanOfRelease :one
select id from release_plans where release_id = $1;

-- name: PlanMatchingRelease :one
select p.id from releases r
join application_release_services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
left join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
join release_plans p on p.tenant_id = r.tenant_id and p.status = 'planned' and p.release_id is null
 and lower(p.version) = lower(r.version) and (p.environment is null or r.environment_id is null or p.environment = lower(en.name))
 and (p.service_id = r.service_id or (p.service_id is null and p.application_id = sv.application_element_id)
      or (p.asset_release_id is null and p.change_id is not null and p.change_id = r.change_id))
where r.id = $1
order by (p.service_id = r.service_id) desc nulls last, (p.application_id = sv.application_element_id) desc nulls last, p.created_at limit 1;

-- name: AttachPlan :exec
update release_plans set release_id = $2, status = 'released', attached_at = now(), updated_at = now() where id = $1;

-- name: PlanChangeToRelease :exec
update releases r set change_id = p.change_id, change_number = c.number, updated_at = now()
from release_plans p join changes c on c.tenant_id = p.tenant_id and c.id = p.change_id
where p.id = sqlc.arg(plan_id) and r.id = sqlc.arg(release_id) and r.change_id is null;

-- name: PlannedChangeNumber :one
select c.number from release_plans p join changes c on c.tenant_id = p.tenant_id and c.id = p.change_id
where p.status = 'planned' and lower(p.version) = lower(sqlc.arg(version)::text) and (p.environment is null or p.environment = sqlc.arg(environment)::text)
  and (p.application_id::text = sqlc.arg(application)::text or p.service_id::text = any(sqlc.arg(service_ids)::text[]))
order by p.created_at limit 1;

-- name: LockPlanStatus :one
select status from release_plans where id = $1 for update;

-- name: CancelPlan :exec
update release_plans set status = 'cancelled', cancelled_by = sqlc.narg(cancelled_by), cancelled_at = now(), cancel_reason = sqlc.arg(reason), updated_at = now() where id = sqlc.arg(id);

-- name: ExcludePlanFromAssetRelease :exec
update asset_releases ar set excluded = array_append(ar.excluded, coalesce(p.service_id, p.application_id)), updated_at = now()
from release_plans p where p.id = $1 and ar.tenant_id = p.tenant_id and ar.id = p.asset_release_id
  and coalesce(p.service_id, p.application_id) is not null and not coalesce(p.service_id, p.application_id) = any(ar.excluded);
