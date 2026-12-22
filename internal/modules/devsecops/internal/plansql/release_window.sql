-- name: ChangeWindows :many
select c.number, coalesce(e.fields->>sqlc.arg(start_key)::text, '')::text as window_start, coalesce(e.fields->>sqlc.arg(end_key)::text, '')::text as window_end
from changes c join elements e on e.tenant_id = c.tenant_id and e.id = c.element_id
where c.number = any(sqlc.arg(numbers)::text[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: PlanWindows :many
select id, window_start, window_end from release_plans where id = any(sqlc.arg(plan_ids)::uuid[]) and window_start is not null;

-- name: CalendarReleases :many
select p.id, p.version, coalesce(ap.title, sp.name, '') as name, coalesce(p.environment, '') as environment, coalesce(en.is_production, false) as production,
  case when p.planned_for is null then null else to_char(p.planned_for, 'YYYY-MM-DD') end as day, coalesce(c.number, '') as change
from release_plans p
left join elements ap on ap.tenant_id = p.tenant_id and ap.id = p.application_id and ap.deleted_at is null
left join spaces sp on sp.tenant_id = p.tenant_id and sp.id = p.space_id
left join environments en on en.tenant_id = p.tenant_id and lower(en.name) = p.environment
left join changes c on c.tenant_id = p.tenant_id and c.id = p.change_id
where p.status = 'planned' and (p.planned_for is not null or p.window_start is not null or c.number is not null)
order by p.planned_for nulls last, p.version limit 500;
