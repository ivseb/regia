-- name: LocalDay :one
select to_char(x, 'YYYY-MM-DD') as day, to_char(x, 'HH24:MI') as hour from (select sqlc.arg(at)::pg_catalog.timestamptz at time zone
coalesce((select t.default_timezone from tenants t where t.id = app_tenant()), 'Europe/Rome') as x) s;

-- name: OpenApprovers :many
select rq.element_id::text as element_id, rq.stage, coalesce(mb.display_name, g.name, b.name, '')::text as approver
from approval_requests rq
join approval_steps st on st.tenant_id = rq.tenant_id and st.request_id = rq.id and st.decision = 'pending'
join approval_step_assignees a on a.tenant_id = st.tenant_id and a.step_id = st.id
left join members mb on mb.tenant_id = a.tenant_id and mb.id = a.member_id
left join groups g on g.tenant_id = a.tenant_id and g.id = a.group_id
left join governance_bodies b on b.tenant_id = a.tenant_id and b.id = a.body_id
where rq.status = 'pending' and rq.element_id = any(sqlc.arg(element_ids)::uuid[])
order by rq.element_id, rq.requested_at, st.ordinal, 3;

-- name: PendingRequestsOf :many
select rq.element_id::text as element_id, rq.id::text as request_id, rq.subject from approval_requests rq
where rq.status = 'pending' and rq.element_id = any(sqlc.arg(element_ids)::uuid[]) order by rq.requested_at desc;

-- name: MeetingItemRequests :many
select i.element_id::text as element_id, rq.id::text as request_id, rq.subject from meeting_items i
join approval_steps st on st.tenant_id = i.tenant_id and st.id = i.step_id
join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
where i.meeting_id = sqlc.arg(meeting_id);

-- name: PriorDecisions :many
select st.request_id::text as request_id, rq.stage,
       coalesce(am.display_name, ab.name, sr.name, st.approver_role_key, '')::text as approver, db.display_name as decided_by, st.decision, st.comment, st.conditions, st.decided_at
from approval_steps st
join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
left join members am on am.tenant_id = st.tenant_id and am.id = st.approver_member_id
left join governance_bodies ab on ab.tenant_id = st.tenant_id and ab.id = st.approver_body_id
left join roles sr on sr.tenant_id = st.tenant_id and sr.key = st.approver_role_key
left join members db on db.tenant_id = st.tenant_id and db.id = st.decided_by
where st.request_id = any(sqlc.arg(request_ids)::uuid[]) and st.decision in ('approved', 'approved_with_conditions', 'rejected', 'deferred')
  and st.meeting_id is distinct from sqlc.arg(meeting_id)::uuid
order by st.decided_at, st.ordinal;

-- name: PendingStepOf :one
select coalesce((select st.id::text from approval_steps st
where st.request_id = sqlc.arg(request_id) and st.decision = 'pending' order by st.ordinal limit 1), '')::text;

-- name: ConflictRoles :many
select sh.element_id::text as element_id, sh.member_id::text as member_id, mb.display_name, r.key::text as key, r.name
from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = any(sqlc.arg(role_keys)::text[])
join members mb on mb.tenant_id = sh.tenant_id and mb.id = sh.member_id
where sh.element_id = any(sqlc.arg(element_ids)::uuid[]) and sh.member_id = any(sqlc.arg(member_ids)::uuid[])
order by mb.display_name, r.key;
