-- name: BookingsByMeeting :many
select b.id, b.meeting_id, e.id as element_id, coalesce(e.ref, '')::text as key, e.title, t.key as type_key, t.name as type_name, bd.id as body_id, bd.name as body,
    m.scheduled_at, m.status as meeting_status, m.held_at, b.status, b.booked_by as booked_by_id, bm.display_name as booked_by, b.booked_at, b.note,
    case when true then to_char(b.promised_at, 'YYYY-MM-DD') end as promised_at, pm.display_name as promised_by, b.promise_note, b.delivered_at, dm.display_name as delivered_by,
    b.outcome_note, b.outcome_page_id, b.delivered_late,
    (b.status = 'held' and b.promised_at is not null and b.delivered_at is null and b.promised_at < (now() at time zone coalesce((select t.default_timezone from tenants t where t.id = app_tenant()), 'Europe/Rome'))::date)::bool as late,
    b.cancelled_at, b.cancel_reason, ms.ref as milestone_key, bd.chair_id, bd.secretary_id, bd.outcome_days
from meeting_bookings b
join meetings m on m.tenant_id = b.tenant_id and m.id = b.meeting_id
join governance_bodies bd on bd.tenant_id = m.tenant_id and bd.id = m.body_id
join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id and e.deleted_at is null
    and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join members bm on bm.tenant_id = b.tenant_id and bm.id = b.booked_by
left join members pm on pm.tenant_id = b.tenant_id and pm.id = b.promised_by
left join members dm on dm.tenant_id = b.tenant_id and dm.id = b.delivered_by
left join elements ms on ms.tenant_id = b.tenant_id and ms.id = b.milestone_id
where b.meeting_id = sqlc.arg(meeting_id) order by m.scheduled_at, b.booked_at, b.id limit 500;

-- name: BookingsByElement :many
select b.id, b.meeting_id, e.id as element_id, coalesce(e.ref, '')::text as key, e.title, t.key as type_key, t.name as type_name, bd.id as body_id, bd.name as body,
    m.scheduled_at, m.status as meeting_status, m.held_at, b.status, b.booked_by as booked_by_id, bm.display_name as booked_by, b.booked_at, b.note,
    case when true then to_char(b.promised_at, 'YYYY-MM-DD') end as promised_at, pm.display_name as promised_by, b.promise_note, b.delivered_at, dm.display_name as delivered_by,
    b.outcome_note, b.outcome_page_id, b.delivered_late,
    (b.status = 'held' and b.promised_at is not null and b.delivered_at is null and b.promised_at < (now() at time zone coalesce((select t.default_timezone from tenants t where t.id = app_tenant()), 'Europe/Rome'))::date)::bool as late,
    b.cancelled_at, b.cancel_reason, ms.ref as milestone_key, bd.chair_id, bd.secretary_id, bd.outcome_days
from meeting_bookings b
join meetings m on m.tenant_id = b.tenant_id and m.id = b.meeting_id
join governance_bodies bd on bd.tenant_id = m.tenant_id and bd.id = m.body_id
join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id and e.deleted_at is null
    and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join members bm on bm.tenant_id = b.tenant_id and bm.id = b.booked_by
left join members pm on pm.tenant_id = b.tenant_id and pm.id = b.promised_by
left join members dm on dm.tenant_id = b.tenant_id and dm.id = b.delivered_by
left join elements ms on ms.tenant_id = b.tenant_id and ms.id = b.milestone_id
where b.element_id = sqlc.arg(element_id) order by m.scheduled_at, b.booked_at, b.id limit 500;

-- name: BookingByID :many
select b.id, b.meeting_id, e.id as element_id, coalesce(e.ref, '')::text as key, e.title, t.key as type_key, t.name as type_name, bd.id as body_id, bd.name as body,
    m.scheduled_at, m.status as meeting_status, m.held_at, b.status, b.booked_by as booked_by_id, bm.display_name as booked_by, b.booked_at, b.note,
    case when true then to_char(b.promised_at, 'YYYY-MM-DD') end as promised_at, pm.display_name as promised_by, b.promise_note, b.delivered_at, dm.display_name as delivered_by,
    b.outcome_note, b.outcome_page_id, b.delivered_late,
    (b.status = 'held' and b.promised_at is not null and b.delivered_at is null and b.promised_at < (now() at time zone coalesce((select t.default_timezone from tenants t where t.id = app_tenant()), 'Europe/Rome'))::date)::bool as late,
    b.cancelled_at, b.cancel_reason, ms.ref as milestone_key, bd.chair_id, bd.secretary_id, bd.outcome_days
from meeting_bookings b
join meetings m on m.tenant_id = b.tenant_id and m.id = b.meeting_id
join governance_bodies bd on bd.tenant_id = m.tenant_id and bd.id = m.body_id
join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id and e.deleted_at is null
    and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join members bm on bm.tenant_id = b.tenant_id and bm.id = b.booked_by
left join members pm on pm.tenant_id = b.tenant_id and pm.id = b.promised_by
left join members dm on dm.tenant_id = b.tenant_id and dm.id = b.delivered_by
left join elements ms on ms.tenant_id = b.tenant_id and ms.id = b.milestone_id
where b.id = sqlc.arg(id) order by m.scheduled_at, b.booked_at, b.id limit 500;

-- name: OfficerTodos :many
select b.id, b.meeting_id, coalesce(e.ref, '')::text as key, e.title, bd.name as body,
    case when b.promised_at is null then 'promise' else 'deliver' end::text as kind, case when true then to_char(b.promised_at, 'YYYY-MM-DD') end as due,
    coalesce(b.promised_at < (now() at time zone coalesce((select t.default_timezone from tenants t where t.id = app_tenant()), 'Europe/Rome'))::date, false)::bool as late
from meeting_bookings b
join meetings m on m.tenant_id = b.tenant_id and m.id = b.meeting_id
join governance_bodies bd on bd.tenant_id = m.tenant_id and bd.id = m.body_id
join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id and e.deleted_at is null
    and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join members bm on bm.tenant_id = b.tenant_id and bm.id = b.booked_by
left join members pm on pm.tenant_id = b.tenant_id and pm.id = b.promised_by
left join members dm on dm.tenant_id = b.tenant_id and dm.id = b.delivered_by
left join elements ms on ms.tenant_id = b.tenant_id and ms.id = b.milestone_id
where b.status = 'held' and b.delivered_at is null and (bd.chair_id = sqlc.arg(member_id)::uuid or bd.secretary_id = sqlc.arg(member_id)::uuid)
order by b.promised_at nulls first, m.scheduled_at, b.id limit 100;
