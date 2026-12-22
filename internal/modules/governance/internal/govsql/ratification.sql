-- name: OffSessionSteps :many
select st.id::text as step_id, rq.id::text as request_id, rq.element_id::text as element_id, e.ref::text as element_key, e.title as element_title,
       rq.subject, rq.stage, st.decision, coalesce(st.comment, '')::text as comment, st.decided_at::pg_catalog.timestamptz as decided_at,
       coalesce(m.display_name, '')::text as decided_by,
       coalesce((select 'EV-' || x.number from vuln_exceptions x where x.tenant_id = rq.tenant_id and x.approval_request_id = rq.id),
                (select de.ref from ext_exception ex join elements de on de.tenant_id = ex.tenant_id and de.id = ex.element_id
                   where ex.tenant_id = rq.tenant_id and ex.approval_request_id = rq.id), '')::text as exception_key
from governance_bodies b
join approval_steps st on st.tenant_id = b.tenant_id and st.approver_body_id = b.id
join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id and e.deleted_at is null
left join members m on m.tenant_id = st.tenant_id and m.id = st.decided_by
where b.id::text = sqlc.arg(body_id)::text and b.ratify_offsession and st.meeting_id is null and st.ratification_outcome is null
  and st.decision in ('approved', 'approved_with_conditions', 'rejected') and st.decided_by is not null
  and (b.ratify_offsession_from is null or st.decided_at >= b.ratify_offsession_from)
order by st.decided_at, st.ordinal;

-- name: MeetingBody :one
select m.body_id::text as body_id, b.name from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
where m.id::text = sqlc.arg(meeting_id)::text;

-- name: RatifySteps :many
update approval_steps st set ratified_meeting_id = sqlc.arg(meeting_id)::uuid, ratified_at = now(), ratification_outcome = sqlc.arg(outcome)
from approval_requests rq
where rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.element_id::text = sqlc.arg(element_id)::text
  and st.approver_body_id::text = sqlc.arg(body_id)::text and st.meeting_id is null and st.ratification_outcome is null
  and st.decision in ('approved', 'approved_with_conditions', 'rejected') and st.decided_by is not null
returning st.id::text as step_id, rq.requested_by, rq.stage;

-- name: BodyRatifies :one
select ratify_offsession from governance_bodies where id::text = sqlc.arg(body_id)::text;
