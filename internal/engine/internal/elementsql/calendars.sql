-- name: ListCalendarLinks :many
select l.calendar_id::text as calendar_id,
    case when l.org_unit_id is not null then 'org_unit' else 'member' end::text as kind,
    coalesce(l.org_unit_id, l.member_id)::text as id,
    coalesce(u.name, m.display_name, '')::text as name
from work_calendar_links l
left join org_units u on u.tenant_id = l.tenant_id and u.id = l.org_unit_id
left join members m on m.tenant_id = l.tenant_id and m.id = l.member_id
order by 2, lower(coalesce(u.name, m.display_name, ''));

-- name: OrgUnitExists :one
select exists (select 1 from org_units where id = @id::uuid) as ok;

-- name: MemberIsLinkable :one
select exists (select 1 from members where id = @id::uuid and status <> 'anonymized') as ok;

-- name: InsertCalendar :exec
insert into work_calendars (tenant_id, id, name, country, national, work_weekdays, is_default)
    values (app_tenant(), @id::uuid, @name::text, @country::text, @national::boolean, @work_weekdays::smallint[], false);

-- name: UpdateCalendar :exec
update work_calendars set name = @name::text, country = @country::text, national = @national::boolean,
    work_weekdays = @work_weekdays::smallint[], updated_at = now()
    where id = @id::uuid;

-- name: DeleteCalendarDays :exec
delete from work_calendar_days where calendar_id = @calendar_id::uuid;

-- name: InsertCalendarDay :exec
insert into work_calendar_days (tenant_id, id, calendar_id, kind, name, date_from, date_to, yearly)
    values (app_tenant(), @id::uuid, @calendar_id::uuid, @kind::text, @name::text, sqlc.arg(date_from)::text::date, sqlc.arg(date_to)::text::date, @yearly::boolean);

-- name: DeleteCalendarLinks :exec
delete from work_calendar_links where calendar_id = @calendar_id::uuid;

-- name: DetachUnitFromCalendars :many
delete from work_calendar_links where org_unit_id = @org_unit_id::uuid returning calendar_id::text as calendar_id;

-- name: DetachMemberFromCalendars :many
delete from work_calendar_links where member_id = @member_id::uuid returning calendar_id::text as calendar_id;

-- name: InsertCalendarUnitLink :exec
insert into work_calendar_links (tenant_id, id, calendar_id, org_unit_id) values (app_tenant(), @id::uuid, @calendar_id::uuid, @org_unit_id::uuid);

-- name: InsertCalendarMemberLink :exec
insert into work_calendar_links (tenant_id, id, calendar_id, member_id) values (app_tenant(), @id::uuid, @calendar_id::uuid, @member_id::uuid);

-- name: DeleteCalendar :exec
delete from work_calendars where id = @id::uuid;
