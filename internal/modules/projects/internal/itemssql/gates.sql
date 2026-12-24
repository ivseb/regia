-- name: LockProjectGate :one
select name, gate_status, gate_enabled, coalesce(gate_context, name) as gate_context from plan_phases where id::text = sqlc.arg(phase_id) and project_id=sqlc.arg(project_id) for update;

-- name: HasEarlierGate :one
select exists(select 1 from plan_phases cur join plan_phases prev on prev.tenant_id=cur.tenant_id and prev.project_id=cur.project_id
where cur.id::text=$1 and prev.ordinal<cur.ordinal and prev.gate_enabled and prev.gate_status<>'approved');

-- name: StartGate :exec
update plan_phases set gate_status = 'pending', gate_request_id = sqlc.arg(request_id)::uuid,waiver=sqlc.arg(waiver) where id::text = sqlc.arg(phase_id);

-- name: CloseGate :one
update plan_phases set gate_status = sqlc.arg(gate_status)::text, closed_at = case when sqlc.arg(gate_status)::text = 'approved' then now() end
where gate_request_id = sqlc.arg(request_id)::uuid returning project_id, name;

-- name: GateDeciders :many
select distinct coalesce(m.display_name, g.name, b.name, '') from approval_step_assignees a
join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id
left join members m on m.tenant_id = a.tenant_id and m.id = a.member_id
left join groups g on g.tenant_id = a.tenant_id and g.id = a.group_id
left join governance_bodies b on b.tenant_id = a.tenant_id and b.id = a.body_id
where st.request_id::text = $1 and st.decision = 'pending' order by 1;

-- name: GateDecision :one
select m.display_name, st.comment, st.decided_at from approval_steps st
left join members m on m.tenant_id = st.tenant_id and m.id = st.decided_by
where st.request_id::text = $1 and st.decision not in ('pending', 'skipped')
order by st.decided_at desc nulls last limit 1;

-- name: NextMeeting :one
select case when count(*) > 0 then min(scheduled_at) end as meeting_at from meetings where body_id::text=$1 and status='planned' and scheduled_at>=now();

-- name: AuthorizedChange :one
with linked as (
    select pr.request_id from project_requests pr where pr.project_id=$1 and pr.carries_request_scope
), candidates as (
    select c.id, c.authorized_at,c.element_id from changes c
    join linked l on l.request_id=c.request_element_id
    where c.kind='change'
)
select ((select count(*)=1 from linked)
and (select count(*)=1 from candidates)
and count(*)=1 and coalesce(bool_and(c.authorized_at is not null
    and (p.window_end is null or p.window_end>=now())
    and (p.planned_for>=current_date or p.window_end>=now())
    and not exists(select 1 from approval_conditions ac join approval_requests ar on ar.id=ac.request_id
        where ar.element_id=c.element_id and ac.status='open')),false))::boolean
from candidates c join release_plans p on p.change_id=c.id and p.status='planned'
join environments e on lower(e.name)=p.environment and e.is_production;

-- name: BodyMembers :many
select m.display_name from governance_body_members bm
join members m on m.tenant_id = bm.tenant_id and m.id = bm.member_id
where bm.body_id::text = $1 order by bm.voting desc, m.display_name limit 12;

-- name: GateSteps :one
select r.requested_at, coalesce(min(s.ordinal) filter(where s.decision='pending'),0)::int as current_step, coalesce(max(s.ordinal),0)::int as total_steps
from approval_requests r left join approval_steps s on s.request_id=r.id and s.tenant_id=r.tenant_id
where r.id::text = sqlc.arg(request_id) group by r.id,r.requested_at;

-- name: GateBody :one
select b.id, b.name from approval_step_assignees a
join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id
join governance_bodies b on b.tenant_id = a.tenant_id and b.id = a.body_id
where st.request_id::text = $1 and st.decision = 'pending' order by b.name limit 1;

-- name: ProjectMeeting :one
select case when count(*) > 0 then min(mt.scheduled_at) end as meeting_at from meetings mt
join meeting_items mi on mi.tenant_id = mt.tenant_id and mi.meeting_id = mt.id
where mt.body_id::text = sqlc.arg(body_id) and mi.element_id::text = sqlc.arg(element_id) and mt.status = 'planned' and mt.scheduled_at >= now();
