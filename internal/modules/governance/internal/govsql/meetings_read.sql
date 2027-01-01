-- name: ListMeetings :many
select m.id, b.id as body_id, b.name as body, b.kind as body_kind, m.title, m.scheduled_at, m.location, m.link, m.status, m.duration_minutes, m.capacity, coalesce(m.series_id::text, '')::text as series_id,
       (select count(*) from meeting_bookings k where k.tenant_id = m.tenant_id and k.meeting_id = m.id and k.status <> 'cancelled')::int as booked,
       (select count(*) from meeting_items i where i.tenant_id = m.tenant_id and i.meeting_id = m.id)::bigint as items,
       (select count(*) from meeting_items i where i.tenant_id = m.tenant_id and i.meeting_id = m.id and i.outcome is not null)::bigint as decided
from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
where (sqlc.narg(from_at)::pg_catalog.timestamptz is null or m.scheduled_at >= sqlc.narg(from_at)::pg_catalog.timestamptz)
  and (sqlc.narg(to_at)::pg_catalog.timestamptz is null or m.scheduled_at < sqlc.narg(to_at)::pg_catalog.timestamptz)
  and (sqlc.arg(body_id)::text = '' or m.body_id::text = sqlc.arg(body_id)::text)
order by m.scheduled_at, m.id limit 500;

-- name: MeetingHead :one
select m.id, b.id as body_id, b.name as body, b.kind as body_kind, m.title, m.scheduled_at, m.location, m.link, m.status, m.convened_at, m.held_at,
       b.chair_id, c.display_name as chair, b.secretary_id, sec.display_name as secretary, m.minutes_text, m.minutes_approved_at, ma.display_name as minutes_approved_by,
       m.minutes_hash, b.quorum, (m.scheduled_at at time zone coalesce((select t.default_timezone from tenants t where t.id = m.tenant_id), 'Europe/Rome')) as local_time,
       m.cancel_reason, m.cancelled_at, cb.display_name as cancelled_by, m.duration_minutes, m.capacity, coalesce(m.series_id::text, '')::text as series_id, m.minutes_based_at, now()::pg_catalog.timestamptz as read_at
from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
left join members c on c.tenant_id = b.tenant_id and c.id = b.chair_id
left join members sec on sec.tenant_id = b.tenant_id and sec.id = b.secretary_id
left join members ma on ma.tenant_id = m.tenant_id and ma.id = m.minutes_approved_by
left join members cb on cb.tenant_id = m.tenant_id and cb.id = m.cancelled_by
where m.id = sqlc.arg(id);

-- name: MeetingHeadLocked :one
select m.id, b.id as body_id, b.name as body, b.kind as body_kind, m.title, m.scheduled_at, m.location, m.link, m.status, m.convened_at, m.held_at,
       b.chair_id, c.display_name as chair, b.secretary_id, sec.display_name as secretary, m.minutes_text, m.minutes_approved_at, ma.display_name as minutes_approved_by,
       m.minutes_hash, b.quorum, (m.scheduled_at at time zone coalesce((select t.default_timezone from tenants t where t.id = m.tenant_id), 'Europe/Rome')) as local_time,
       m.cancel_reason, m.cancelled_at, cb.display_name as cancelled_by, m.duration_minutes, m.capacity, coalesce(m.series_id::text, '')::text as series_id, m.minutes_based_at, now()::pg_catalog.timestamptz as read_at
from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
left join members c on c.tenant_id = b.tenant_id and c.id = b.chair_id
left join members sec on sec.tenant_id = b.tenant_id and sec.id = b.secretary_id
left join members ma on ma.tenant_id = m.tenant_id and ma.id = m.minutes_approved_by
left join members cb on cb.tenant_id = m.tenant_id and cb.id = m.cancelled_by
where m.id = sqlc.arg(id) for update of m;

-- name: MeetingItems :many
select i.ordinal, e.id as element_id, coalesce(e.ref, '')::text as key, e.title, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       coalesce(d.is_mandatory, false)::bool as is_mandatory,
       case when true then coalesce(
         (select rq.amount_cents from approval_requests rq where rq.tenant_id = e.tenant_id and rq.element_id = e.id
            order by rq.requested_at desc limit 1), d.estimate_high_cents) end as amount_cents,
       d.score, i.proposed,
       exists (select 1 from approval_step_assignees a
         join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id and st.decision = 'pending'
         join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.status = 'pending'
         where a.tenant_id = e.tenant_id and a.body_id = sqlc.arg(body_id)::uuid and rq.element_id = e.id)::bool as step_active,
       i.outcome, i.note, i.conditions, dm.display_name as decided_by, i.decided_at, i.purpose, t.key as type_key, t.name as type_name,
       coalesce(i.ask, '')::text as ask, left(coalesce(e.body_text, ''), 300)::text as summary,
       coalesce(bm.display_name, '')::text as booked_by
from meeting_items i
join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = i.tenant_id and e.id = i.element_id
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join ext_demand d on d.tenant_id = e.tenant_id and d.element_id = e.id
left join members dm on dm.tenant_id = i.tenant_id and dm.id = i.decided_by
left join meeting_bookings bk on bk.tenant_id = i.tenant_id and bk.meeting_id = i.meeting_id and bk.element_id = i.element_id and bk.status = 'booked'
left join members bm on bm.tenant_id = bk.tenant_id and bm.id = bk.booked_by
where i.meeting_id = sqlc.arg(meeting_id) order by i.ordinal, e.number;

-- name: BodyProposals :many
select e.id as element_id, coalesce(e.ref, '')::text as key, e.title, coalesce(o.name, '')::text as state, coalesce(d.is_mandatory, false)::bool as is_mandatory,
       rq.amount_cents, d.score, rq.requested_at, t.key as type_key, t.name as type_name
from approval_step_assignees a
join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id and st.decision = 'pending'
join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.status = 'pending'
join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join ext_demand d on d.tenant_id = e.tenant_id and d.element_id = e.id
where a.body_id = sqlc.arg(body_id)::uuid
  and not exists (select 1 from meeting_items i where i.tenant_id = e.tenant_id and i.meeting_id = sqlc.arg(meeting_id)::uuid and i.element_id = e.id)
  and not exists (select 1 from meeting_items i join meetings om on om.tenant_id = i.tenant_id and om.id = i.meeting_id
                  where i.tenant_id = e.tenant_id and i.element_id = e.id and i.outcome is null and om.id <> sqlc.arg(meeting_id)::uuid
                    and om.status in ('planned','convened','held'))
order by coalesce(d.is_mandatory, false) desc, d.score desc nulls last, rq.requested_at;

-- name: MeetingAttendance :many
select a.member_id, mb.display_name, (a.voting and mb.status = 'active')::bool as voting, a.present from meeting_attendance a
join members mb on mb.tenant_id = a.tenant_id and mb.id = a.member_id
where a.meeting_id = sqlc.arg(meeting_id) order by mb.display_name;
