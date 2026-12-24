-- name: ApplicationIDByRef :one
select e.id::text as id from elements e
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.deleted_at is null and (lower(a.code) = lower(sqlc.arg(ref)::text) or e.id = (select element_ref_id(sqlc.arg(ref)::text)) or e.id::text = sqlc.arg(ref)::text)
order by (lower(a.code) = lower(sqlc.arg(ref)::text)) desc nulls last limit 1;

-- name: ServiceByName :one
select id::text as id, application_element_id, mapping_source from services where lower(name) = lower(sqlc.arg(name)::text);

-- name: InsertService :exec
insert into services (tenant_id, id, name, repository, provider, url, application_element_id,
	declared_application, mapping_source, first_seen_at, last_seen_at, created_at)
values (app_tenant(), sqlc.arg(id), sqlc.arg(name), sqlc.narg(repository), sqlc.narg(provider), sqlc.narg(url), sqlc.narg(application_id),
	sqlc.narg(declared_application), sqlc.narg(mapping_source), sqlc.narg(seen_at), sqlc.narg(seen_at), sqlc.arg(created_at));

-- name: UpdateServiceFromIngest :exec
update services set
	repository = coalesce(sqlc.narg(repository), repository), provider = coalesce(sqlc.narg(provider), provider), url = coalesce(sqlc.narg(url), url),
	declared_application = coalesce(sqlc.narg(declared_application), declared_application),
	application_element_id = sqlc.narg(application_id), mapping_source = case when sqlc.narg(application_id)::uuid is distinct from application_element_id then sqlc.arg(source)::text else mapping_source end,
	first_seen_at = case when sqlc.arg(touch)::boolean then coalesce(first_seen_at, sqlc.arg(now)) else first_seen_at end,
	last_seen_at = case when sqlc.arg(touch)::boolean then sqlc.arg(now) else last_seen_at end
where id = sqlc.arg(id);

-- name: RemapServiceDeployments :exec
update deployments set application_element_id = sqlc.narg(application_id) where service_id = sqlc.arg(service_id);

-- name: RemapServiceFindings :exec
update findings set application_element_id = sqlc.narg(application_id) where service_id = sqlc.arg(service_id);

-- name: ClearServiceIntakeOwner :exec
update services set intake_owner_id=null where id=$1 and intake_owner_id is not null;

-- name: AddServiceComponentUsages :exec
insert into component_usages (tenant_id, application_element_id, component_id)
select distinct app_tenant(), sqlc.arg(application_id)::uuid, sc.component_id from sbom_components sc join sboms b on b.tenant_id = sc.tenant_id and b.id = sc.sbom_id
where b.service_id = sqlc.arg(service_id) on conflict do nothing;

-- name: EnvironmentByNameOrAlias :one
select id::text as id, is_production from environments where lower(name) = sqlc.arg(name)::text or sqlc.arg(name)::text = any(aliases) order by lower(name) = sqlc.arg(name)::text desc limit 1;

-- name: EnvironmentByName :one
select id::text as id, is_production from environments where lower(name) = sqlc.arg(name)::text;

-- name: InsertEnvironment :exec
insert into environments (tenant_id, id, name, is_production, ordinal, kind) values (app_tenant(), $1, $2, $3, $4, $5)
on conflict do nothing;

-- name: EnvironmentName :one
select name from environments where id = $1;

-- name: ChangesByNumbers :many
select id::text as id, number, aliases, coalesce(request_element_id::text, '')::text as request, coalesce(element_id::text, '')::text as element from changes
where number = any(sqlc.arg(numbers)::text[]) or aliases && sqlc.arg(numbers)::text[] order by (number = sqlc.arg(number)::text) desc, created_at;

-- name: InsertChange :exec
insert into changes (tenant_id, id, number, aliases, title) values (app_tenant(), $1, $2, $3, $4);

-- name: MoveReleasesChange :exec
update releases set change_id = sqlc.arg(keep) where change_id = sqlc.arg(drop);

-- name: MoveDeploymentsChange :exec
update deployments set change_id = sqlc.arg(keep) where change_id = sqlc.arg(drop);

-- name: MoveCandidatesChange :exec
update release_candidates set change_id = sqlc.arg(keep) where change_id = sqlc.arg(drop);

-- name: MoveWaitingChange :exec
update deployments_waiting set change_id = sqlc.arg(keep) where change_id = sqlc.arg(drop);

-- name: MovePlansChange :exec
update release_plans set change_id = sqlc.arg(keep) where change_id = sqlc.arg(drop);

-- name: MoveAssetReleasesChange :exec
update asset_releases set change_id = sqlc.arg(keep) where change_id = sqlc.arg(drop);

-- name: DeleteChange :exec
delete from changes where id = $1;

-- name: SetChangeElement :exec
update changes set element_id = $2 where id = $1;

-- name: MergeChange :exec
update changes set number = sqlc.arg(number), aliases = sqlc.arg(aliases), title = coalesce(nullif(sqlc.arg(title)::text, ''), title),
	request_element_id = coalesce(request_element_id, sqlc.narg(request_id)), updated_at = now() where id = sqlc.arg(id);

-- name: SetChangeRequestFromIngest :exec
update changes set request_element_id = $2, request_source = $3, updated_at = now() where id = $1;

-- name: RequestByKeys :one
select e.id::text as id from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
where e.deleted_at is null and e.number is not null and e.id = any (array(select element_ref_id(x) from unnest(sqlc.arg(numbers)::text[]) x)) limit 1;

-- name: RequestByField :one
select e.id::text as id from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
where e.deleted_at is null and e.fields @> jsonb_build_object(sqlc.arg(field)::text, sqlc.arg(value)::text) limit 1;
