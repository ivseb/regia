-- name: ChangeElementID :one
select element_id from changes where id = $1;

-- name: ChangeFileCard :one
select coalesce(e.ref, '')::text as ref, e.title, coalesce(so.name, '')::text as state,
	coalesce((select name from options where id::text = e.fields->>'classe_change'), '')::text as class,
	coalesce((select name from options where id::text = e.fields->>'impatto_change'), '')::text as impact,
	coalesce((select name from options where id::text = e.fields->>'esposizione_change'), '')::text as exposure,
	coalesce(e.fields->>'rischio_change', '')::text as risk, coalesce(e.fields->>'modello_standard', '')::text as model,
	coalesce(e.fields->>'finestra_inizio', '')::text as window_start, coalesce(e.fields->>'finestra_fine', '')::text as window_end, coalesce(e.fields->>'strategia_rollback', '')::text as rollback,
	case when e.fields->>'giorni_osservazione' ~ '^[0-9]+$' then (e.fields->>'giorni_osservazione')::int end as observation_days,
	coalesce((select name from options where id::text = e.fields->>'esito_change'), '')::text as outcome
from elements e left join options so on so.tenant_id = e.tenant_id and so.id = e.state_id
where e.id = $1;

-- name: ChangeFileRoles :many
select r.key, string_agg(coalesce(m.display_name, g.name, ''), ', ' order by coalesce(m.display_name, g.name, ''))::text as holders
from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
where sh.element_id = sqlc.arg(element_id)::uuid and r.key in ('change_manager', 'application_owner', 'operations_owner') group by r.key;

-- name: ChangeFileAuthorization :one
select c.authorized_at, coalesce(m.display_name, '')::text as authorized_by, coalesce(c.authorized_via, '')::text as via, coalesce(c.authorization_ref, '')::text as ref
from changes c left join members m on m.tenant_id = c.tenant_id and m.id = c.authorized_by where c.id = $1;

-- name: ChangeFileRequests :many
select rq.id::text, rq.stage, rq.status, coalesce(m.display_name, '')::text as requested_by, rq.requested_at, rq.closed_at
from approval_requests rq left join members m on m.tenant_id = rq.tenant_id and m.id = rq.requested_by
where rq.element_id = sqlc.arg(element_id)::uuid and rq.subject = 'stage_gate' order by rq.requested_at;

-- name: ChangeFileSteps :many
select coalesce(m.display_name, b.name, r.name, st.approver_role_key, '')::text as approver, st.decision, coalesce(d.display_name, '')::text as decided_by, st.decided_at,
	coalesce(st.comment, '')::text as comment, coalesce(st.conditions, '')::text as conditions, mt.scheduled_at
from approval_steps st
left join members m on m.tenant_id = st.tenant_id and m.id = st.approver_member_id
left join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id
left join roles r on r.tenant_id = st.tenant_id and r.key = st.approver_role_key
left join members d on d.tenant_id = st.tenant_id and d.id = st.decided_by
left join meetings mt on mt.tenant_id = st.tenant_id and mt.id = st.meeting_id
where st.request_id = $1 order by st.ordinal, st.id;

-- name: ChangeFileConditions :many
select c.text, coalesce(o.display_name, '')::text as owner, case when true then c.due_date::text end as due, c.status, c.met_at
from approval_conditions c left join members o on o.tenant_id = c.tenant_id and o.id = c.owner_id
where c.request_id = $1 order by c.ordinal;

-- name: ChangeFileMeetings :many
select b.name, m.scheduled_at, coalesce(mi.outcome, '')::text as outcome, coalesce(mi.note, '')::text as note, coalesce(mi.conditions, '')::text as conditions
from meeting_items mi join meetings m on m.tenant_id = mi.tenant_id and m.id = mi.meeting_id
join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
where mi.element_id = $1 order by m.scheduled_at;

-- name: ChangeFileVerifications :many
select v.item, v.outcome, v.note, coalesce(m.display_name, '')::text as decided_by, v.decided_at
from change_verifications v left join members m on m.tenant_id = v.tenant_id and m.id = v.decided_by
where v.change_id = $1 order by v.ordinal;

-- name: ChangeFileHandover :one
select coalesce(m.display_name, '')::text as handed_by, a.created_at from activities a
left join members m on m.tenant_id = a.tenant_id and m.id = a.actor_id
where a.element_id = $1 and a.kind = 'state' and a.field_key = 'state' and a.added->>'name' = 'Consegnato all''esercizio'
order by a.id desc limit 1;
