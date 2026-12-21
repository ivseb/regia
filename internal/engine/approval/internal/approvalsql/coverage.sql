-- name: OpenElementsOfType :one
select count(*) from elements e
where e.type_id = $1 and e.deleted_at is null and e.process_version_id is not null
  and not exists (select 1 from options o where o.tenant_id = e.tenant_id and o.id = e.state_id and o.category in ('done', 'cancelled'));

-- name: ActiveGroupMembers :one
select count(*) from group_effective_members(sqlc.arg(group_id)::uuid) gm(member_id)
	join members m on m.id = gm.member_id and m.status = 'active';

-- name: ActiveBodyVoters :one
select count(*) from body_effective_members(sqlc.arg(body_id)::uuid) bm
	join members m on m.id = bm.member_id and m.status = 'active' where bm.voting;

-- name: IsActiveMember :one
select count(*) from members where id::text = $1 and status = 'active';

-- name: RoleGaps :many
select r.key, coalesce(nullif(r.name, ''), r.key)::text as name, count(e.id) as open_count
from unnest(sqlc.arg(roles)::text[]) k(key)
join roles r on r.key = k.key
left join elements e on e.type_id = sqlc.arg(type_id) and e.deleted_at is null
	and not exists (select 1 from options o where o.tenant_id = e.tenant_id and o.id = e.state_id and o.category in ('done', 'cancelled'))
	and not exists (select from role_signer_level(e.id, r.key))
group by r.key, r.name
having count(e.id) > 0
order by r.name;

-- name: PhaseContributors :one
select array(select phase_contributors(p.id)::text)::text[] as contributors
from plan_phases p where p.tenant_id = app_tenant() and p.project_id = sqlc.arg(project_id) and p.id = sqlc.arg(phase_id);

-- name: CoverSteps :many
update approval_steps n set decision = 'skipped', comment = sqlc.arg(note)::text
where n.request_id = sqlc.arg(request_id) and n.decision = 'pending' and exists (
	select 1 from approval_steps b where b.request_id = sqlc.arg(source_id) and b.decision in ('approved', 'approved_with_conditions')
	  and ((n.approver_role_key is not null and b.approver_role_key = n.approver_role_key)
	    or (n.approver_body_id is not null and b.approver_body_id = n.approver_body_id)
	    or (n.approver_member_id is not null and (b.approver_member_id = n.approver_member_id or b.decided_by = n.approver_member_id))))
returning n.id::text as id;

-- name: ApproverNamesOfSteps :many
select coalesce(m.display_name, b.name, r.name, st.approver_role_key, '')::text as name
from approval_steps st
left join members m on m.tenant_id = st.tenant_id and m.id = st.approver_member_id
left join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id
left join roles r on r.tenant_id = st.tenant_id and r.key = st.approver_role_key
where st.id = any(sqlc.arg(ids)::uuid[]) order by st.ordinal, st.id;

-- name: ApproverNamesPending :many
select coalesce(m.display_name, b.name, r.name, st.approver_role_key, '')::text as name
from approval_steps st
left join members m on m.tenant_id = st.tenant_id and m.id = st.approver_member_id
left join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id
left join roles r on r.tenant_id = st.tenant_id and r.key = st.approver_role_key
where st.request_id = sqlc.arg(request_id)::uuid and st.decision = 'pending' order by st.ordinal, st.id;

-- name: ApproveRequest :exec
update approval_requests set status = 'approved', closed_at = now() where id = $1;

-- name: PendingStageGate :one
select id::text as id, stage, coalesce(policy_id::text, '')::text as policy_id from approval_requests
where element_id = $1 and subject = 'stage_gate' and status = 'pending' order by requested_at desc limit 1 for update;

