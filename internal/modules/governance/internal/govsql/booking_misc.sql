-- name: OutcomeFacts :one
select case when true then (select min(promised_at) from meeting_bookings where element_id = sqlc.arg(element_id)::uuid and status = 'held' and promised_at is not null and delivered_at is null) end as due,
    coalesce((select bool_or(promised_at < (now() at time zone coalesce((select t.default_timezone from tenants t where t.id = app_tenant()), 'Europe/Rome'))::date) from meeting_bookings where element_id = sqlc.arg(element_id)::uuid and status = 'held' and promised_at is not null and delivered_at is null), false)::bool as late;

-- name: BookedElements :many
select element_id::text from meeting_bookings where meeting_id = sqlc.arg(meeting_id) and status = 'booked' order by booked_at, id;

-- name: BookingFiles :many
select a.id, a.name, a.size_bytes, a.mime_type from meeting_bookings b
join attachments a on a.tenant_id = b.tenant_id and a.element_id = b.element_id and a.id = any(b.attachment_ids) and a.removed_at is null
where b.id = sqlc.arg(booking_id) order by a.created_at, a.id;

-- name: MemberName :one
select display_name from members where id = sqlc.arg(id);

-- name: MeetingWindow :one
select capacity, duration_minutes, (select count(*) from meeting_bookings b where b.meeting_id = m.id and b.status <> 'cancelled')::int as booked
from meetings m where m.id = sqlc.arg(id);

-- name: HoldsRoleOn :one
select exists (select 1 from role_assignments sh where sh.element_id = sqlc.arg(element_id)::uuid
and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)::uuid));

-- name: CountElementAttachments :one
select count(*)::int as n from attachments where element_id = sqlc.arg(element_id) and removed_at is null and id::text = any(sqlc.arg(ids)::text[]);

-- name: BookingAudience :many
select distinct x::text as member_id from (
    select booked_by x from meeting_bookings where id = sqlc.arg(booking_id)::uuid::uuid
    union select sh.member_id from role_assignments sh where sh.element_id = sqlc.arg(element_id)::uuid and sh.member_id is not null
    union select e.reporter_id from elements e where e.id = sqlc.arg(element_id)::uuid and e.reporter_id is not null
    union select w.member_id from watchers w where w.element_id = sqlc.arg(element_id)::uuid and not w.muted) s where x is not null;

-- name: BookingMilestone :one
select coalesce(milestone_id::text, '')::text from meeting_bookings where id = sqlc.arg(id);

-- name: SetBookingMilestone :exec
update meeting_bookings set milestone_id = sqlc.arg(milestone_id) where id = sqlc.arg(id);
