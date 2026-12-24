-- name: AssetByRef :one
select e.id::text, e.ref, e.title from elements e join ext_logical_asset x on x.tenant_id = e.tenant_id and x.element_id = e.id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and (e.id = (select element_ref_id(sqlc.arg(ref)::text)) or e.id::text = sqlc.arg(ref)::text) limit 1;

-- name: AssetRows :many
select e.id::text as application_id, e.ref, a.code, e.title, coalesce(sv.id::text, '')::text as service_id, coalesce(sv.name, '')::text as service, (not c.composed)::boolean as shared
from (select r.target_id, r.tenant_id, bool_or(rt.key = 'composed_of') as composed from relations r
	join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key in ('composed_of', 'uses')
	where r.source_id = $1 group by 1, 2) c
join elements e on e.tenant_id = c.tenant_id and e.id = c.target_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
left join application_release_services sv on sv.tenant_id = e.tenant_id and sv.application_element_id = e.id
	and (select count(*) from application_release_services s2 where s2.tenant_id = e.tenant_id and s2.application_element_id = e.id) > 1
order by not c.composed, lower(e.title), e.id, lower(sv.name);

-- name: ChangeRequestOf :one
select re.ref, re.title from changes c
left join elements re on re.tenant_id = c.tenant_id and re.id = c.request_element_id and re.deleted_at is null
  and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id)) where c.id = $1;

-- name: LoadAssetRelease :one
select ar.asset_id::text, ar.change_id::text, c.number, ar.environment, ar.note, case when ar.planned_for is null then null else to_char(ar.planned_for, 'YYYY-MM-DD') end as planned_for
from asset_releases ar join changes c on c.tenant_id = ar.tenant_id and c.id = ar.change_id
join elements e on e.tenant_id = ar.tenant_id and e.id = ar.asset_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
where ar.id = $1 and ar.cancelled_at is null;

-- name: AssetReleaseExists :one
select exists (select 1 from asset_releases where asset_id = $1 and change_id = $2 and environment = $3 and cancelled_at is null);

-- name: AssetReleaseOtherExists :one
select exists (select 1 from asset_releases where asset_id = $1 and change_id = $2 and environment = $3 and cancelled_at is null and id <> $4);

-- name: InsertAssetRelease :exec
insert into asset_releases (tenant_id, id, asset_id, change_id, environment, created_by) values (app_tenant(), $1, $2, $3, $4, $5);

-- name: AssetReleaseOut :one
select exists (select 1 from release_plans where asset_release_id = sqlc.arg(id)::uuid and status = 'released');

-- name: ElementTitle :one
select title from elements where id = $1;

-- name: SetAssetReleaseChange :exec
update asset_releases set change_id = $2, updated_at = now() where id = $1;

-- name: SetAssetPlansChange :exec
update release_plans set change_id = sqlc.arg(change_id)::uuid, updated_at = now() where asset_release_id = sqlc.arg(asset_release_id)::uuid and status = 'planned';

-- name: SetAssetPlanVersion :exec
update release_plans set version = $2, planned_for = sqlc.narg(planned_for)::text::date, updated_at = now() where id = $1;

-- name: SaveAssetRelease :exec
-- Chi salva decide solo sulle righe che vede: un'esclusione che riguarda un'applicazione riservata a lui nascosta resta com'era.
update asset_releases ar set planned_for = sqlc.narg(planned_for)::text::date, note = $2, updated_at = now(),
	excluded = sqlc.arg(excluded)::uuid[] || array(
		select x from unnest(ar.excluded) x
		where x <> all(sqlc.arg(excluded)::uuid[]) and exists (
			select 1 from elements ap
			where ap.confidential_root_id is not null and not conf_viewer_ok(ap.confidential_root_id)
				and (ap.id = x or ap.id = (select sv.application_element_id from services sv where sv.id = x))))
where ar.id = $1;

-- name: AdoptAssetPlan :execrows
update release_plans set asset_release_id = sqlc.arg(asset_release_id)::uuid, change_id = sqlc.arg(change_id)::uuid, planned_for = sqlc.narg(planned_for)::text::date, updated_at = now()
where status = 'planned' and asset_release_id is null and lower(version) = lower(sqlc.arg(version)::text) and environment = sqlc.arg(environment)::text
  and application_id = sqlc.arg(application_id)::uuid and coalesce(service_id::text, '') = sqlc.arg(service_id)::text and (change_id is null or change_id = sqlc.arg(change_id)::uuid);

-- name: CancelAssetRelease :exec
update asset_releases set cancelled_by = $2, cancelled_at = now(), cancel_reason = $3, updated_at = now() where id = $1;

-- name: RelAssets :many
select ar.id::text, e.ref, e.title, ar.environment, ar.planned_for::timestamptz as planned_for, ar.created_at, ar.change_id::text,
	coalesce((select jsonb_agg(jsonb_build_object('name', x.name, 'application_ref', x.ref) order by lower(x.name)) from (
		select a.title as name, a.ref from elements a where a.tenant_id = ar.tenant_id and a.id = any(ar.excluded) and a.deleted_at is null
			and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
		union all
		select sv.name, a.ref from application_release_services sv join elements a on a.tenant_id = sv.tenant_id and a.id = sv.application_element_id and a.deleted_at is null
			and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
		where sv.tenant_id = ar.tenant_id and sv.id = any(ar.excluded)) x), '[]')::jsonb as excluded
from asset_releases ar
join elements e on e.tenant_id = ar.tenant_id and e.id = ar.asset_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
where ar.cancelled_at is null order by ar.created_at;
