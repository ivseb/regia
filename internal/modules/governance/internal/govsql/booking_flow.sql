-- name: LockMeetingForBooking :one
select m.body_id, bd.name, (bd.bookable and not bd.archived)::bool as bookable, m.capacity, m.status, m.scheduled_at
from meetings m join governance_bodies bd on bd.tenant_id = m.tenant_id and bd.id = m.body_id where m.id = sqlc.arg(id) for update of m;

-- name: CountActiveBookings :one
select count(*)::int from meeting_bookings where meeting_id = sqlc.arg(meeting_id) and status <> 'cancelled';

-- name: ExistingBooking :one
select id, status from meeting_bookings where meeting_id = sqlc.arg(meeting_id) and element_id = sqlc.arg(element_id);

-- name: HasOtherOpenBooking :one
select exists (select 1 from meeting_bookings b join meetings m on m.tenant_id = b.tenant_id and m.id = b.meeting_id
where b.element_id = sqlc.arg(element_id) and m.body_id = sqlc.arg(body_id) and b.status = 'booked' and b.meeting_id <> sqlc.arg(meeting_id));

-- name: RebookBooking :exec
update meeting_bookings set status = 'booked', booked_by = sqlc.narg(booked_by)::uuid, booked_at = now(), note = sqlc.arg(note), attachment_ids = sqlc.arg(attachment_ids)::uuid[],
cancelled_at = null, cancelled_by = null, cancel_reason = null where id = sqlc.arg(id);

-- name: CreateBooking :one
insert into meeting_bookings (tenant_id, meeting_id, element_id, booked_by, note, attachment_ids)
values (app_tenant(), sqlc.arg(meeting_id), sqlc.arg(element_id), sqlc.narg(booked_by)::uuid, sqlc.arg(note), sqlc.arg(attachment_ids)::uuid[]) returning id::text;

-- name: ItemProposal :one
select proposed, purpose from meeting_items where meeting_id = sqlc.arg(meeting_id) and element_id = sqlc.arg(element_id);

-- name: ConfirmItem :exec
update meeting_items set proposed = false where meeting_id = sqlc.arg(meeting_id) and element_id = sqlc.arg(element_id);

-- name: LockBookingForCancel :one
select b.element_id, b.status, m.status as meeting_status, bd.id as body_id, bd.name as body, b.booked_by, bd.chair_id, bd.secretary_id, m.scheduled_at
from meeting_bookings b join meetings m on m.tenant_id = b.tenant_id and m.id = b.meeting_id
join governance_bodies bd on bd.tenant_id = m.tenant_id and bd.id = m.body_id
where b.id = sqlc.arg(id) and b.meeting_id = sqlc.arg(meeting_id) for update of b;

-- name: DeleteUndecidedItem :exec
delete from meeting_items where meeting_id = sqlc.arg(meeting_id) and element_id = sqlc.arg(element_id) and outcome is null;

-- name: CancelBooking :exec
update meeting_bookings set status = 'cancelled', cancelled_at = now(), cancelled_by = sqlc.narg(cancelled_by)::uuid, cancel_reason = sqlc.narg(reason) where id = sqlc.arg(id);

-- name: ReorderBookedItems :exec
with ord as (
    select i.element_id, row_number() over (order by (b.booked_at is null), b.booked_at, i.ordinal, i.element_id) as n
    from meeting_items i left join meeting_bookings b on b.tenant_id = i.tenant_id and b.meeting_id = i.meeting_id
        and b.element_id = i.element_id and b.status = 'booked'
    where i.meeting_id = sqlc.arg(meeting_id))
update meeting_items i set ordinal = ord.n from ord where i.meeting_id = sqlc.arg(meeting_id) and i.element_id = ord.element_id and i.ordinal <> ord.n
    and exists (select 1 from meeting_bookings b where b.meeting_id = sqlc.arg(meeting_id) and b.status = 'booked');

-- name: HoldBookings :exec
update meeting_bookings set status = 'held' where meeting_id = sqlc.arg(meeting_id) and status = 'booked';

-- name: CancelWindowBookings :many
update meeting_bookings set status = 'cancelled', cancelled_at = now(), cancelled_by = sqlc.narg(cancelled_by)::uuid, cancel_reason = sqlc.narg(reason)
where meeting_id = sqlc.arg(meeting_id) and status = 'booked' returning id::text as id, element_id::text as element_id, booked_by;

-- name: RemoveBookedItem :one
update meeting_bookings set status = 'cancelled', cancelled_at = now(), cancelled_by = sqlc.narg(cancelled_by)::uuid, cancel_reason = coalesce(sqlc.narg(reason)::text, 'punto tolto dall''ordine del giorno')
where meeting_id = sqlc.arg(meeting_id) and element_id = sqlc.arg(element_id) and status = 'booked' returning id::text as id, booked_by;

-- name: PromiseBooking :exec
update meeting_bookings set promised_at = sqlc.arg(promised_at), promised_by = sqlc.narg(promised_by)::uuid, promised_on = now(), promise_note = sqlc.arg(note),
remind_before_at = null, remind_after_at = null where id = sqlc.arg(id);

-- name: DeliverBooking :one
update meeting_bookings set delivered_at = now(), delivered_by = sqlc.narg(delivered_by)::uuid, outcome_note = sqlc.arg(note)::text, outcome_page_id = sqlc.narg(page_id)::uuid,
delivered_late = coalesce(promised_at < (now() at time zone coalesce((select t.default_timezone from tenants t where t.id = app_tenant()), 'Europe/Rome'))::date, false) where id = sqlc.arg(id)::uuid returning delivered_late::bool as late;

-- name: LockBookingForOfficer :one
select status, (delivered_at is not null)::bool as delivered from meeting_bookings where id = sqlc.arg(id) and meeting_id = sqlc.arg(meeting_id) for update;
