-- name: RequestRef :one
select e.id, e.ref::text as key, e.title, q.key as template_key,
  (case when true then (select c.version from questionnaire_templates c where c.key = q.key and c.status = 'published') end) as template_current
from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join questionnaire_templates q on q.id = sqlc.arg(template_id)
where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = sqlc.arg(request_id);

-- name: WorkPackageRef :one
select e.id, e.ref::text as key, e.title, ap.title as application
from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join ext_work_package x on x.tenant_id = e.tenant_id and x.element_id = e.id
left join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = $1;

-- name: ImpactRef :one
select e.id, e.ref::text as key, e.title, ap.title as application
from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join ext_impact x on x.tenant_id = e.tenant_id and x.element_id = e.id
join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = $1;

-- name: ImpactOptions :many
select e.id, e.ref::text as key, ap.title as application from scope_impacts x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
where x.request_id = $1 and coalesce(o.category, '') <> 'cancelled' order by e.number;

-- name: WorkPackageOptions :many
select e.id, e.ref::text as key, coalesce(ap.title, e.title)::text as application from ext_work_package x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
where x.project_id = $1 and coalesce(o.category, '') <> 'cancelled' order by e.number;
