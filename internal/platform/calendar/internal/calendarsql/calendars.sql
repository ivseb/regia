-- name: ListCalendars :many
select id::text as id, name, country, national, work_weekdays::int[] as work_weekdays, is_default, updated_at
from work_calendars order by is_default desc, lower(name);

-- name: ListCalendarDays :many
select calendar_id::text as calendar_id, id::text as id, kind, name, to_char(date_from, 'YYYY-MM-DD')::text as date_from,
	to_char(date_to, 'YYYY-MM-DD')::text as date_to, yearly
from work_calendar_days order by date_from, id;

-- name: ListCalendarLinks :many
select calendar_id::text as calendar_id, org_unit_id, member_id from work_calendar_links;

-- name: ListUnitParents :many
select id::text as id, parent_id::text as parent_id from org_units where parent_id is not null;

-- name: ListMemberUnits :many
select r.member_id::text as member_id, r.unit_id::text as unit_id from (
		select member_id, unit_id from unit_members
		union select manager_id, id from org_units where manager_id is not null) r
	join org_units u on u.id = r.unit_id order by lower(u.name), u.id;

-- name: DefaultCalendarID :one
select id::text as id from work_calendars where is_default;

-- name: InsertDefaultCalendar :exec
insert into work_calendars (tenant_id, id, name, country, national, work_weekdays, is_default)
values (app_tenant(), sqlc.arg(id), 'Calendario aziendale', 'IT', true, '{1,2,3,4,5}', true)
on conflict do nothing;
