-- name: RequestWindow :many
select r.id::text as id, r.ref::text as key, r.title, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       r.start_at, r.due_at, d.desired_date, d.regulatory_deadline, coalesce(d.is_mandatory, false)::boolean as is_mandatory, d.driver,
       (select count(*) from delivery_impacts x join elements ie on ie.tenant_id = x.tenant_id and ie.id = x.element_id
          and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id)) where x.request_id = r.id)::bigint as impacts,
       (select count(*) from delivery_impacts x join elements ie on ie.tenant_id = x.tenant_id and ie.id = x.element_id
          and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id)) and ie.start_at is not null where x.request_id = r.id)::bigint as scheduled,
       coalesce(o.ordinal, 0)::int as phase_index,
       exists (select 1 from project_requests pr join elements pe on pe.tenant_id = pr.tenant_id and pe.id = pr.project_id
          and pe.deleted_at is null and (pe.confidential_root_id is null or conf_viewer_ok(pe.confidential_root_id))
          left join options po on po.tenant_id=pe.tenant_id and po.id=pe.state_id
          where pr.request_id = r.id and coalesce(po.category,'') <> 'cancelled')::boolean as in_project
from elements r
join spaces s on s.tenant_id = r.tenant_id and s.id = r.space_id
join element_types t on t.tenant_id = r.tenant_id and t.id = r.type_id and t.key = 'business_request'
left join options o on o.tenant_id = r.tenant_id and o.id = r.state_id
left join ext_demand d on d.tenant_id = r.tenant_id and d.element_id = r.id
where r.deleted_at is null and (r.confidential_root_id is null or conf_viewer_ok(r.confidential_root_id)) and not r.is_draft and r.id = sqlc.arg(id)::uuid;

-- name: OpenRoadmap :many
select r.id::text as id, r.ref::text as key, r.title, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       r.start_at, r.due_at, d.desired_date, d.regulatory_deadline, coalesce(d.is_mandatory, false)::boolean as is_mandatory, d.driver,
       (select count(*) from delivery_impacts x join elements ie on ie.tenant_id = x.tenant_id and ie.id = x.element_id
          and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id)) where x.request_id = r.id)::bigint as impacts,
       (select count(*) from delivery_impacts x join elements ie on ie.tenant_id = x.tenant_id and ie.id = x.element_id
          and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id)) and ie.start_at is not null where x.request_id = r.id)::bigint as scheduled,
       coalesce(o.ordinal, 0)::int as phase_index,
       exists (select 1 from project_requests pr join elements pe on pe.tenant_id = pr.tenant_id and pe.id = pr.project_id
          and pe.deleted_at is null and (pe.confidential_root_id is null or conf_viewer_ok(pe.confidential_root_id))
          left join options po on po.tenant_id=pe.tenant_id and po.id=pe.state_id
          where pr.request_id = r.id and coalesce(po.category,'') <> 'cancelled')::boolean as in_project
from elements r
join spaces s on s.tenant_id = r.tenant_id and s.id = r.space_id
join element_types t on t.tenant_id = r.tenant_id and t.id = r.type_id and t.key = 'business_request'
left join options o on o.tenant_id = r.tenant_id and o.id = r.state_id
left join ext_demand d on d.tenant_id = r.tenant_id and d.element_id = r.id
where r.deleted_at is null and (r.confidential_root_id is null or conf_viewer_ok(r.confidential_root_id)) and not r.is_draft and coalesce(o.category, '') not in ('done', 'cancelled') order by coalesce(r.start_at, d.desired_date::pg_catalog.timestamptz, d.regulatory_deadline::pg_catalog.timestamptz, r.created_at), r.number limit 1000;

-- name: FullRoadmap :many
select r.id::text as id, r.ref::text as key, r.title, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       r.start_at, r.due_at, d.desired_date, d.regulatory_deadline, coalesce(d.is_mandatory, false)::boolean as is_mandatory, d.driver,
       (select count(*) from delivery_impacts x join elements ie on ie.tenant_id = x.tenant_id and ie.id = x.element_id
          and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id)) where x.request_id = r.id)::bigint as impacts,
       (select count(*) from delivery_impacts x join elements ie on ie.tenant_id = x.tenant_id and ie.id = x.element_id
          and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id)) and ie.start_at is not null where x.request_id = r.id)::bigint as scheduled,
       coalesce(o.ordinal, 0)::int as phase_index,
       exists (select 1 from project_requests pr join elements pe on pe.tenant_id = pr.tenant_id and pe.id = pr.project_id
          and pe.deleted_at is null and (pe.confidential_root_id is null or conf_viewer_ok(pe.confidential_root_id))
          left join options po on po.tenant_id=pe.tenant_id and po.id=pe.state_id
          where pr.request_id = r.id and coalesce(po.category,'') <> 'cancelled')::boolean as in_project
from elements r
join spaces s on s.tenant_id = r.tenant_id and s.id = r.space_id
join element_types t on t.tenant_id = r.tenant_id and t.id = r.type_id and t.key = 'business_request'
left join options o on o.tenant_id = r.tenant_id and o.id = r.state_id
left join ext_demand d on d.tenant_id = r.tenant_id and d.element_id = r.id
where r.deleted_at is null and (r.confidential_root_id is null or conf_viewer_ok(r.confidential_root_id)) and not r.is_draft order by coalesce(r.start_at, d.desired_date::pg_catalog.timestamptz, d.regulatory_deadline::pg_catalog.timestamptz, r.created_at), r.number limit 1000;

-- name: ImpactTasks :many
select e.id::text as id, e.ref::text as key, ap.title as application, case when true then x.team_id::text end as team_id, t.name as team,
       coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       e.start_at, e.due_at, case when true then x.estimate_effort_days::float8 end as effort_days,
       coalesce((select array_agg(rel.target_id::text order by rel.target_id) from relations rel
                 join relation_types rt on rt.tenant_id = rel.tenant_id and rt.id = rel.type_id and rt.key = 'depends_on'
                 where rel.source_id = e.id), '{}')::text[] as depends_on,
       coalesce(unit_weekly_hours(t.id)::float8 / 8, 0)::float8 as capacity
from delivery_impacts x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
where x.request_id = sqlc.arg(request_id)::uuid
order by e.start_at nulls last, e.number;

-- name: RequestOfImpact :one
select x.request_id::text as request_id from delivery_impacts x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
where x.element_id::text = sqlc.arg(impact_id)::text and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: SetRequestWindow :exec
update elements set start_at = sqlc.arg(start_at)::pg_catalog.timestamptz, due_at = sqlc.arg(due_at)::pg_catalog.timestamptz, updated_by = sqlc.narg(updated_by)::uuid where id = sqlc.arg(id)::uuid;

-- name: SetImpactDates :exec
update elements set start_at = sqlc.arg(start_at)::pg_catalog.timestamptz, due_at = sqlc.arg(due_at)::pg_catalog.timestamptz, version = version + 1, updated_by = sqlc.narg(updated_by)::uuid where id = sqlc.arg(id)::uuid;

-- name: FitRequestWindow :exec
update elements r set start_at = w.s, due_at = w.e from (
	select min(e.start_at) s, max(e.due_at) e from delivery_impacts x
	join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.start_at is not null
	left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
	where x.request_id = sqlc.arg(request_id)::uuid and coalesce(o.category, '') <> 'cancelled') w
where r.id = sqlc.arg(request_id)::uuid and w.s is not null;
