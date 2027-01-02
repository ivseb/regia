-- name: Grantors :many
select distinct m.display_name from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id and r.key = 'tenant_admin'
join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id and m.status = 'active' and m.member_type = 'standard'
where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
order by 1 limit 3;

-- name: ReleaseEnvironments :many
select name from environments order by ordinal, name;

-- name: ReleaseApplications :many
select coalesce(ap.ref, '') as key, coalesce(xa.code, '') as code, ap.title as name
from elements ap
left join ext_application xa on xa.tenant_id = ap.tenant_id and xa.element_id = ap.id
where ap.deleted_at is null and (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id))
  and (exists (select 1 from application_release_services sv where sv.tenant_id = ap.tenant_id and sv.application_element_id = ap.id
        and exists (select 1 from releases r where r.tenant_id = sv.tenant_id and r.service_id = sv.id))
    or exists (select 1 from release_plans p where p.tenant_id = ap.tenant_id and p.application_id = ap.id))
order by lower(ap.title), ap.id;

-- name: ProjectSpaces :many
select key, name from spaces where kind = 'project' and not archived order by name;

-- name: SpaceByRef :one
select id from spaces where key = upper(sqlc.arg(ref)::text) or id::text = sqlc.arg(ref)::text limit 1;

-- name: ServiceByName :one
select id, application_element_id from application_release_services where lower(name) = lower($1);

-- name: DefaultPlanEnvironment :one
select lower(e.name) from environments e where e.is_production and not e.ignored
order by (select count(*) from installations i where i.tenant_id = e.tenant_id and i.environment_id = e.id and i.retired_at is null) desc, e.ordinal, e.name limit 1;

-- name: PlanEnvironmentByName :one
select lower(e.name) from environments e where lower(e.name) = sqlc.arg(name)::text or sqlc.arg(name)::text = any(e.aliases)
order by lower(e.name) = sqlc.arg(name)::text desc, e.ordinal, e.name limit 1;

-- name: RequestElementRef :one
select e.ref from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id where e.id = $1;

-- name: ChangeElementNumber :one
select coalesce(c.number, e.ref) from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'change'
left join changes c on c.tenant_id = e.tenant_id and c.element_id = e.id
where e.id = $1 and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
limit 1;

-- name: LinkChangeRequestManual :exec
update changes set request_element_id = $2, request_source = 'manual', updated_at = now() where id = $1;
