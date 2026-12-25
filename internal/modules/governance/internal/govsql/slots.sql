-- name: WindowAt :one
select (((sqlc.arg(day)::text)::date + (sqlc.arg(hhmm)::text)::time) at time zone coalesce((select t.default_timezone from tenants t where t.id = app_tenant()), 'Europe/Rome'))::pg_catalog.timestamptz as at;

-- name: WindowExists :one
select exists (select 1 from meetings where body_id = sqlc.arg(body_id) and scheduled_at = sqlc.arg(at) and capacity is not null and status <> 'cancelled');

-- name: WindowExistsOther :one
select exists (select 1 from meetings where body_id = sqlc.arg(body_id) and scheduled_at = sqlc.arg(at) and capacity is not null and status <> 'cancelled' and id <> sqlc.arg(meeting_id));

-- name: CreateWindow :one
insert into meetings (tenant_id, body_id, scheduled_at, status, title, location, link, created_by, capacity, duration_minutes, series_id)
values (app_tenant(), sqlc.arg(body_id), sqlc.arg(at), 'planned', sqlc.arg(title), sqlc.arg(location), sqlc.arg(link), sqlc.narg(created_by)::uuid, sqlc.arg(capacity), sqlc.arg(duration_minutes), sqlc.narg(series_id)::uuid) returning id::text;

-- name: SeedAttendance :exec
insert into meeting_attendance (tenant_id, meeting_id, member_id, voting, present)
select app_tenant(), sqlc.arg(meeting_id), e.member_id, e.voting, false from body_effective_members(sqlc.arg(body_id)) e
join members m on m.id = e.member_id and m.status = 'active';

-- name: MeetingCapacity :one
select capacity from meetings where id = sqlc.arg(id);

-- name: SlotsByIds :many
select m.id, bd.id as body_id, bd.name, m.scheduled_at, m.duration_minutes, m.capacity::int as capacity,
       (select count(*) from meeting_bookings b where b.tenant_id = m.tenant_id and b.meeting_id = m.id and b.status <> 'cancelled')::int as booked,
       bd.slot_minutes, m.location, m.link, m.status
from meetings m join governance_bodies bd on bd.tenant_id = m.tenant_id and bd.id = m.body_id
where m.capacity is not null and m.id::text = any(sqlc.arg(ids)::text[]) order by m.scheduled_at, m.id limit 300;

-- name: SlotsInRange :many
select m.id, bd.id as body_id, bd.name, m.scheduled_at, m.duration_minutes, m.capacity::int as capacity,
       (select count(*) from meeting_bookings b where b.tenant_id = m.tenant_id and b.meeting_id = m.id and b.status <> 'cancelled')::int as booked,
       bd.slot_minutes, m.location, m.link, m.status
from meetings m join governance_bodies bd on bd.tenant_id = m.tenant_id and bd.id = m.body_id
where m.capacity is not null
  and m.scheduled_at >= coalesce(sqlc.narg(from_at)::pg_catalog.timestamptz, now() - interval '12 hours')
  and (sqlc.narg(to_at)::pg_catalog.timestamptz is null or m.scheduled_at < sqlc.narg(to_at)::pg_catalog.timestamptz)
  and (sqlc.arg(body_id)::text = '' or m.body_id::text = sqlc.arg(body_id)::text)
  and (not sqlc.arg(only_open)::bool or (m.status in ('planned', 'convened') and m.scheduled_at > now()))
  and m.status <> 'cancelled' and bd.bookable and not bd.archived
order by m.scheduled_at, m.id limit 300;

-- name: SlotBookers :many
select b.meeting_id::text as meeting_id, e.ref::text as ref, e.title, coalesce(m.display_name, '')::text as booked_by
from meeting_bookings b join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join members m on m.tenant_id = b.tenant_id and m.id = b.booked_by
where b.meeting_id::text = any(sqlc.arg(meeting_ids)::text[]) and b.status <> 'cancelled' order by b.booked_at;

-- name: TenantsWithPromises :many
select distinct tenant_id::text as tenant_id from meeting_bookings where status = 'held' and promised_at is not null and delivered_at is null;

-- name: DueReminders :many
select b.id::text as id, b.element_id::text as element_id, b.meeting_id::text as meeting_id, to_char(b.promised_at, 'YYYY-MM-DD') as promised_on, bd.id::text as body_id, bd.name as body_name,
       (b.promised_at < (now() at time zone coalesce((select t.default_timezone from tenants t where t.id = app_tenant()), 'Europe/Rome'))::date)::bool as overdue
from meeting_bookings b join meetings m on m.tenant_id = b.tenant_id and m.id = b.meeting_id
join governance_bodies bd on bd.tenant_id = m.tenant_id and bd.id = m.body_id
where b.status = 'held' and b.promised_at is not null and b.delivered_at is null
  and ((b.remind_before_at is null and b.promised_at - 1 <= (now() at time zone coalesce((select t.default_timezone from tenants t where t.id = app_tenant()), 'Europe/Rome'))::date)
    or (b.remind_after_at is null and b.promised_at < (now() at time zone coalesce((select t.default_timezone from tenants t where t.id = app_tenant()), 'Europe/Rome'))::date))
order by b.promised_at, b.id for update of b;

-- name: MarkRemindBefore :exec
update meeting_bookings set remind_before_at = now() where id = sqlc.arg(id);

-- name: MarkRemindAfter :exec
update meeting_bookings set remind_after_at = now(), remind_before_at = coalesce(remind_before_at, now()) where id = sqlc.arg(id);

-- name: SlotBookings :many
select element_id, booked_by from meeting_bookings where meeting_id = sqlc.arg(meeting_id) and status = 'booked';

-- name: CountBookedSlots :one
select count(*)::int from meeting_bookings where meeting_id = sqlc.arg(meeting_id) and status = 'booked';

-- name: CountSlotPeople :one
select count(distinct x)::int as people from (
    select b.booked_by as x from meeting_bookings b where b.meeting_id = any(sqlc.arg(ids)::uuid[]) and b.status = 'booked'
    union select a.member_id from meeting_attendance a where a.meeting_id = any(sqlc.arg(ids)::uuid[])
    union select e.member_id from meetings m join body_effective_members(m.body_id) e on true join members p on p.id = e.member_id and p.status = 'active'
      where m.id = any(sqlc.arg(ids)::uuid[]) and m.status = 'planned'
    union select g.chair_id from meetings m join governance_bodies g on g.id = m.body_id where m.id = any(sqlc.arg(ids)::uuid[])
    union select g.secretary_id from meetings m join governance_bodies g on g.id = m.body_id where m.id = any(sqlc.arg(ids)::uuid[])) s
where x is not null and x::text <> sqlc.arg(actor_id)::text;

-- name: RescheduleMeeting :exec
update meetings set scheduled_at = sqlc.arg(at) where id = sqlc.arg(id);

-- name: OfficerIDs :many
select x::text as id from governance_bodies b, unnest(array[b.chair_id, b.secretary_id]) x where b.id = sqlc.arg(body_id) and x is not null;
