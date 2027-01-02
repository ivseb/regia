-- name: PlanByItem :one
select coalesce(
(select project_id from ext_work_package where element_id = sqlc.arg(item_id)),
(select project_id from ext_plan_activity where element_id = sqlc.arg(item_id)),
(select project_id from ext_milestone where element_id = sqlc.arg(item_id)))::text;

-- name: ItemProject :one
select project_id, 'work_package'::text as kind from ext_work_package where element_id = sqlc.arg(item_id)
union all select project_id, 'plan_activity' from ext_plan_activity where element_id = sqlc.arg(item_id)
union all select project_id, 'milestone' from ext_milestone where element_id = sqlc.arg(item_id)
limit 1;

-- name: ListItems :many
with items as (
    select x.project_id, x.element_id id, 'work_package' kind, x.phase_id, null::uuid parent_id, case when x.delivery_mode is not null then x.delivery_mode end as mode, x.team_id,
           x.application_id, x.supplier_id, x.estimate_effort_days eff, x.weight, coalesce(x.impact_id, x.restart_impact_id) impact_id, false contractual, null::numeric pct
    from ext_work_package x where x.project_id = any(sqlc.arg(project_ids)::uuid[])
    union all
    select a.project_id, a.element_id, 'plan_activity', w.phase_id, a.work_package_id, null, null, null, null, a.estimate_effort_days, null, null, false, a.percent
    from ext_plan_activity a left join ext_work_package w on w.tenant_id = a.tenant_id and w.element_id = a.work_package_id
    where a.project_id = any(sqlc.arg(project_ids)::uuid[])
    union all
    select m.project_id, m.element_id, 'milestone', m.phase_id, m.work_package_id, null, null, null, null, null, null, null, m.contractual, null
    from ext_milestone m where m.project_id = any(sqlc.arg(project_ids)::uuid[]))
select i.project_id, i.id, e.ref::text as ref, e.title, i.kind, i.phase_id, i.parent_id,
       coalesce(o.name, '') as state, coalesce(o.category, '') as state_category, e.start_at, e.due_at, i.mode as delivery_mode, i.team_id, t.name as team,
       i.application_id, ap.title as application, i.supplier_id, su.title as supplier, e.assignee_id, mb.display_name as assignee,
       case when i.eff is not null then i.eff::float8 end as effort_days, case when i.weight is not null then i.weight::float8 end as weight, i.contractual, case when i.pct is not null then i.pct::float8 end as activity_percent,
       i.impact_id, im.ref as impact_ref, im.title as impact_title,
       (select case when pp.percent is not null then pp.percent::float8 end from ext_plan_progress pp where pp.element_id = i.id order by pp.created_at desc limit 1) as declared,
       coalesce((select jsonb_agg(jsonb_build_object('id', rel.target_id::text, 'kind', coalesce(rel.attrs->>'kind', 'fs'),
                   'lag', coalesce((rel.attrs->>'lag')::int, 0)) order by rel.created_at)
                 from relations rel join relation_types rt on rt.tenant_id = rel.tenant_id and rt.id = rel.type_id and rt.key = 'depends_on'
                 where rel.source_id = i.id), '[]'::jsonb) as deps,
       coalesce(unit_weekly_hours(t.id)::float8 / 8, 0)::float8 as capacity
from items i
join elements e on e.tenant_id = app_tenant() and e.id = i.id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join org_units t on t.tenant_id = e.tenant_id and t.id = i.team_id
left join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = e.tenant_id and ap.id = i.application_id
left join elements su on (su.confidential_root_id is null or conf_viewer_ok(su.confidential_root_id)) and su.tenant_id = e.tenant_id and su.id = i.supplier_id
left join members mb on mb.tenant_id = e.tenant_id and mb.id = e.assignee_id
left join elements im on im.tenant_id = e.tenant_id and im.id = i.impact_id and im.deleted_at is null and (im.confidential_root_id is null or conf_viewer_ok(im.confidential_root_id))
left join spaces ims on ims.tenant_id = im.tenant_id and ims.id = im.space_id
order by e.start_at nulls last, e.number;

-- name: ProjectDetails :many
select x.element_id as project_id, x.template, x.program_id, pg.ref as program_ref, pg.title as program_title,
x.tolerance_days, case when x.tolerance_budget_pct is not null then x.tolerance_budget_pct::float8 end as tolerance_budget_pct,
       case when x.deadline is not null then x.deadline::timestamp with time zone end as deadline from ext_project x
left join elements pg on pg.tenant_id = x.tenant_id and pg.id = x.program_id and pg.deleted_at is null and (pg.confidential_root_id is null or conf_viewer_ok(pg.confidential_root_id))
left join spaces ps on ps.tenant_id = pg.tenant_id and ps.id = pg.space_id
where x.element_id = any(sqlc.arg(project_ids)::uuid[]);

-- name: ProjectRequests :many
select pr.project_id, r.id, r.ref::text as ref, r.title, coalesce(o.name, '') as state, pr.carries_request_scope
from project_requests pr
join elements r on r.tenant_id = pr.tenant_id and r.id = pr.request_id and r.deleted_at is null and (r.confidential_root_id is null or conf_viewer_ok(r.confidential_root_id))
join spaces s on s.tenant_id = r.tenant_id and s.id = r.space_id
left join options o on o.tenant_id = r.tenant_id and o.id = r.state_id
where pr.project_id = any(sqlc.arg(project_ids)::uuid[]) order by pr.created_at;

-- name: RequestTargets :many
select pr.project_id, case when min(d.regulatory_deadline) is not null then min(d.regulatory_deadline)::timestamp with time zone end as regulatory,
       case when min(d.desired_date) is not null then min(d.desired_date)::timestamp with time zone end as desired from project_requests pr
join ext_demand d on d.tenant_id = pr.tenant_id and d.element_id = pr.request_id where pr.project_id = any(sqlc.arg(project_ids)::uuid[]) group by pr.project_id;

-- name: ListPhases :many
select project_id, id, name, ordinal, gate_enabled, gate_status, gate_request_id, gate_from_model,waiver,coalesce(gate_context, name) as gate_context, closed_at
from plan_phases where project_id = any(sqlc.arg(project_ids)::uuid[]) order by ordinal, created_at;

-- name: VisibleEpics :many
select e.id, e.ref::text as ref, e.title from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = any(sqlc.arg(ids)::uuid[]) order by s.key, e.number;
