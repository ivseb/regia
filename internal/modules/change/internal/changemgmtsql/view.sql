-- name: ChangeHeader :one
select c.number, c.aliases, re.ref as request_key, re.title as request_title, ro.name as request_state from changes c
left join elements re on re.tenant_id = c.tenant_id and re.id = c.request_element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
left join options ro on ro.tenant_id = re.tenant_id and ro.id = re.state_id
where c.id = $1;

-- name: ChangeDeployments :many
select sv.name as service, d.version, en.name as environment, en.is_production as production, d.status, d.started_at as at
from deployments d join environments en on en.tenant_id = d.tenant_id and en.id = d.environment_id
left join services sv on sv.tenant_id = d.tenant_id and sv.id = d.service_id
where d.change_id = $1
  and not exists (select 1 from elements ap where ap.id = d.application_element_id and ap.confidential_root_id is not null and not conf_viewer_ok(ap.confidential_root_id))
order by d.started_at desc limit 50;

-- name: ConcernedApplications :many
select e.ref::text as key, coalesce(a.code, '')::text as code, e.title from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(relation_key)
join elements e on e.tenant_id = r.tenant_id and e.id = r.target_id and e.deleted_at is null
  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
where r.source_id = sqlc.arg(source_id) order by lower(e.title), e.id;
