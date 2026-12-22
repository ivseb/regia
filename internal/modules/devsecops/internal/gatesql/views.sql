-- name: ListEnvironments :many
select id, name, is_production, ordinal from environments order by ordinal, name;

-- name: RequestPhases :many
select o.name, coalesce(o.category, '')::text as category, min(o.ordinal)::int as first_ordinal from options o
where o.category is not null and not o.archived and o.option_set_id in (
	select o2.option_set_id from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
	join options o2 on o2.tenant_id = e.tenant_id and o2.id = e.state_id)
group by 1, 2 order by 3, 1;

-- name: ObjectScopedRoles :many
select key::text as key, name from roles where 'object' = any(scopes) order by name;

-- name: RequestImpactApplications :many
select distinct application_id from scope_impacts where request_id = $1 and application_id is not null order by 1 limit 7;

-- name: ChangeOfElement :one
select id, number from changes where element_id = sqlc.arg(element_id)::uuid;

-- name: LastDecisionVersion :one
select coalesce(d.version, '')::text from gate_decisions d where d.application_element_id::text = sqlc.arg(app_id)::text and d.environment = sqlc.arg(env)
order by d.created_at desc limit 1;

-- name: LiveVersion :one
select d.version from application_deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
where d.application_element_id::text = sqlc.arg(app_id)::text and lower(e.name) = lower(sqlc.arg(env)::text) and (sqlc.arg(service)::text='' or d.service_id in (select id from services where name=sqlc.arg(service)::text)) and d.status = 'succeeded' order by d.started_at desc limit 1;

-- name: ApplicationsByEnvironment :many
select distinct en.name, s.application_element_id::text as application_id
from installations i
join environments en on en.tenant_id = i.tenant_id and en.id = i.environment_id
join services s on s.tenant_id = i.tenant_id and s.id = i.service_id
join elements ap on ap.tenant_id = s.tenant_id and ap.id = s.application_element_id
where i.retired_at is null and s.archived_at is null and (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id));
