-- name: Teams :many
select id::text, name from org_units
where kind = 'team' and ((sqlc.arg(team) <> '' and id::text = sqlc.arg(team)) or (sqlc.arg(space) <> '' and space_id = (select id from spaces where key = sqlc.arg(space)))) order by name;

-- name: IncomingWork :many
-- Le parti ancora da accettare ci sono sempre, anche senza date o fuori dal periodo: aspettano una risposta adesso.
with tm as (
	select id, name from org_units
	where kind = 'team' and ((sqlc.arg(team) <> '' and id::text = sqlc.arg(team)) or (sqlc.arg(space) <> '' and space_id = (select id from spaces where key = sqlc.arg(space))))),
items as (
	select w.element_id id, 'work_package' kind, w.project_id, w.phase_id, null::uuid wp_id, w.delivery_mode mode,
	       w.estimate_effort_days eff, tm.name team
	from ext_work_package w join tm on tm.id = w.team_id
	union all
	select a.element_id, 'plan_activity', a.project_id, w.phase_id, a.work_package_id, w.delivery_mode, a.estimate_effort_days, tm.name
	from ext_plan_activity a
	join ext_work_package w on w.tenant_id = a.tenant_id and w.element_id = a.work_package_id
	join tm on tm.id = w.team_id)
select i.id::text, e.ref::text as ref, e.title, i.kind, p.id::text, p.ref::text as project_ref, p.title as project_title, ph.name as phase,
       wp.id as work_package_id, wp.ref as package_ref, wp.title as package_title, i.mode, i.team,
       coalesce(o.name, '') as state, coalesce(o.category, ''), e.start_at, e.due_at, coalesce(i.eff::float8, null) as effort
from items i
join elements e on e.tenant_id = app_tenant() and e.id = i.id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join elements p on p.tenant_id = e.tenant_id and p.id = i.project_id and p.deleted_at is null and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
join spaces pp on pp.tenant_id = p.tenant_id and pp.id = p.space_id
left join options po on po.tenant_id = p.tenant_id and po.id = p.state_id
left join plan_phases ph on ph.tenant_id = e.tenant_id and ph.id = i.phase_id
left join elements wp on (wp.confidential_root_id is null or conf_viewer_ok(wp.confidential_root_id)) and wp.tenant_id = e.tenant_id and wp.id = i.wp_id
left join spaces wps on wps.tenant_id = wp.tenant_id and wps.id = wp.space_id
where coalesce(o.category, '') not in ('done', 'cancelled') and coalesce(po.category, '') not in ('done', 'cancelled')
  and ((i.kind = 'work_package' and o.category = 'todo')
    or (coalesce(e.start_at, e.due_at)::date <= sqlc.arg(to_date)::date and coalesce(e.due_at, e.start_at)::date >= sqlc.arg(from_date)::date))
order by coalesce(e.start_at, e.due_at), pp.key, p.number, i.kind = 'plan_activity', e.number;

-- name: Epics :many
select e.id::text, e.ref::text as ref, e.title from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = any(sqlc.arg(ids)::uuid[]) order by s.key, e.number;
