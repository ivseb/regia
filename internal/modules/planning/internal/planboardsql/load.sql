-- name: TeamsForLoad :many
select id::text as id, name, coalesce(unit_weekly_hours(id)::float8 / 8, 0)::float8 as capacity from org_units where kind = 'team' and not archived order by name;

-- name: TeamEfforts :many
select x.team_id::text as team_id, e.start_at::pg_catalog.timestamptz as start_at, e.due_at::pg_catalog.timestamptz as due_at, x.estimate_effort_days::float8 as effort_days
from delivery_impacts x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.team_id is not null and e.start_at is not null and e.due_at is not null and x.estimate_effort_days > 0
  and coalesce(o.category, '') not in ('done', 'cancelled') and e.start_at <= sqlc.arg(to_at)::pg_catalog.timestamptz and e.due_at >= sqlc.arg(from_at)::pg_catalog.timestamptz;

-- name: RequestTeamEfforts :many
select x.request_id::text as request_id, x.team_id::text as team_id, e.start_at::pg_catalog.timestamptz as start_at, e.due_at::pg_catalog.timestamptz as due_at, x.estimate_effort_days::float8 as effort_days
from delivery_impacts x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.team_id is not null and e.start_at is not null and e.due_at is not null and x.estimate_effort_days > 0
  and x.request_id = any(sqlc.arg(request_ids)::uuid[]) and coalesce(o.category, '') not in ('done', 'cancelled')
  and e.start_at <= sqlc.arg(to_at)::pg_catalog.timestamptz and e.due_at >= sqlc.arg(from_at)::pg_catalog.timestamptz;

-- name: LastPlannedDue :one
select case when true then (select max(e.due_at) from delivery_impacts x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.due_at is not null and x.team_id is not null) end as last_due;

-- name: TeamAbsences :many
select tm.unit_id::text as unit_id, case when true then m.weekly_hours::float8 end as weekly_hours, tm.allocation_pct,
       a.from_date, a.to_date, case when true then a.hours_per_day::float8 end as hours_per_day
from unit_members tm
join org_units t on t.tenant_id = tm.tenant_id and t.id = tm.unit_id and t.kind = 'team'
join members m on m.tenant_id = tm.tenant_id and m.id = tm.member_id
join member_absences a on a.tenant_id = tm.tenant_id and a.member_id = tm.member_id
where a.to_date >= sqlc.arg(from_date)::text::date and a.from_date <= sqlc.arg(to_date)::text::date;
