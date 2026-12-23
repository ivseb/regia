-- name: MemberJobProfile :one
select job_profile from members where id = $1;

-- name: InsertWorkLog :exec
insert into work_logs (tenant_id, id, element_id, member_id, work_date, minutes, role_key, activity_type, text, created_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(element_id), sqlc.arg(member_id), sqlc.arg(work_date)::date, sqlc.arg(minutes), sqlc.narg(role_key), 'work', sqlc.narg(text), sqlc.arg(member_id));

-- name: InsertCellLog :exec
insert into work_logs (tenant_id, id, element_id, member_id, work_date, minutes, role_key, activity_type, created_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(element_id), sqlc.arg(member_id), sqlc.arg(work_date)::date, sqlc.arg(minutes), sqlc.narg(role_key), 'work', sqlc.arg(member_id));

-- name: ElementTimeEntries :many
select w.id::text as id, coalesce(e.ref, '') as element_key, w.member_id::text as member_id, m.display_name as member, to_char(w.work_date, 'YYYY-MM-DD') as date, w.minutes, w.text
from work_logs w
join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = w.tenant_id and e.id = w.element_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join members m on m.tenant_id = w.tenant_id and m.id = w.member_id
where w.element_id = sqlc.arg(element_id) and (sqlc.narg(members)::text[] is null or w.member_id::text = any(sqlc.narg(members)::text[]))
order by w.work_date desc, w.created_at desc limit 200;

-- name: ElementTimeTotals :one
with recursive fam(id) as (select sqlc.arg(element_id)::uuid union select c.id from elements c join fam f on c.parent_id = f.id where c.deleted_at is null and (c.confidential_root_id is null or conf_viewer_ok(c.confidential_root_id)))
select coalesce((select sum(minutes) from work_logs where element_id = sqlc.arg(element_id)::uuid), 0)::bigint as minutes,
       coalesce((select sum(minutes) from work_logs where element_id in (select id from fam)), 0)::bigint as total_minutes,
       coalesce(sqlc.narg(members)::text[] is not null and exists (select 1 from work_logs where element_id = sqlc.arg(element_id)::uuid and not member_id::text = any(sqlc.narg(members)::text[])), false)::bool as partial;

-- name: WorkLogOf :one
select element_id::text as element_id, member_id::text as member_id, work_date from work_logs where id::text = $1;

-- name: DeleteWorkLog :exec
delete from work_logs where id::text = $1;

-- name: CellLogs :many
select id::text as id, minutes from work_logs where member_id = sqlc.arg(member_id) and element_id = sqlc.arg(element_id) and work_date = sqlc.arg(work_date)::date
order by created_at desc, id for update;

-- name: AddLogMinutes :exec
update work_logs set minutes = minutes + sqlc.arg(delta)::int, updated_at = now() where id::text = sqlc.arg(id)::text;

-- name: SubLogMinutes :exec
update work_logs set minutes = minutes - sqlc.arg(delta)::int, updated_at = now() where id::text = sqlc.arg(id)::text;

-- name: DayMinutes :one
select coalesce(sum(minutes), 0)::bigint from work_logs where member_id = sqlc.arg(member_id) and work_date = sqlc.arg(work_date)::date;

-- name: WeekMinutes :one
select coalesce(sum(minutes), 0)::bigint from work_logs where member_id = sqlc.arg(member_id) and work_date between sqlc.arg(week)::date and sqlc.arg(week)::date + 6;

-- name: PreviousWeekCells :many
select element_id::text as element_id, (work_date - sqlc.arg(week)::date + 7)::int as day, sum(minutes)::int as minutes
from work_logs where member_id = sqlc.arg(member_id) and work_date between sqlc.arg(week)::date - 7 and sqlc.arg(week)::date - 1 group by element_id, work_date;

-- name: CellLogExists :one
select exists (select 1 from work_logs where member_id = sqlc.arg(member_id) and element_id::text = sqlc.arg(element_id)::text and work_date = sqlc.arg(work_date)::date);

-- name: ElementGone :one
select not exists (select 1 from elements e left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
	where e.id::text = $1 and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and coalesce(o.category, '') <> 'cancelled');

-- name: ElementMinutes :many
-- Tutte le ore registrate su queste attività; people limita alle persone che chi guarda può leggere (null: tutte).
select element_id::text as element_id, sum(minutes)::bigint as minutes from work_logs
where element_id = any(sqlc.arg(ids)::text[]::uuid[])
  and (sqlc.narg(people)::text[] is null or member_id = any(sqlc.narg(people)::text[]::uuid[]))
group by element_id;
