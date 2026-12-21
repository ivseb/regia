-- name: StepAdminForUpdate :one
select st.request_id::text as request_id, coalesce(rq.element_id::text, '')::text as element_id, rq.status, st.decision,
	coalesce(p.stage, '')::text as stage, rq.subject, coalesce(et.key, '')::text as type_key, coalesce(rq.requested_by::text, '')::text as requested_by,
	coalesce(rq.policy_id::text, '')::text as policy_id, st.ordinal,
	st.approver_member_id as member_id, st.approver_body_id as body_id, st.approver_role_key as role_key, st.approver_pool as pool
from approval_steps st
join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
left join approval_policies p on p.tenant_id = rq.tenant_id and p.id = rq.policy_id
left join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id
left join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id
where st.id = $1
for update of st, rq;

-- name: ReassignTargetName :one
select display_name from members where id = $1 and status = 'active'
	and member_type not in ('requester', 'service') and (access_until is null or access_until > now());

-- name: ClearStepMembers :exec
delete from approval_step_members where step_id = $1;

-- name: ClearStepSignatures :exec
delete from approval_step_signatures where step_id = $1;

-- name: ReassignStepTo :exec
update approval_steps set approver_member_id = sqlc.arg(member_id), approver_body_id = null, approver_role_key = null, approver_group_id = null,
	approver_pool = false, reassigned_from = sqlc.arg(from_label), reassigned_by = sqlc.narg(by)::uuid, reassigned_at = now(), reassign_reason = sqlc.arg(reason)
where id = sqlc.arg(id);

-- name: RefreshAssignees :exec
select approval_refresh_assignees($1);

-- name: ActiveStepOrdinal :one
select min(ordinal)::int from approval_steps where request_id = $1 and decision = 'pending';

-- name: ReassignRecipients :many
select sqlc.arg(member_id)::uuid::text as member_id union select d.to_member_id::text from delegations d
where d.from_member_id = sqlc.arg(member_id)::uuid and d.scope in ('approvals', 'all') and now() between d.valid_from and d.valid_to;

-- name: RequestStage :one
select stage from approval_requests where id = $1;

-- name: ReassignStepViews :many
select st.id::text as id, (st.decision = 'pending' and rq.status = 'pending')::bool as open,
	coalesce(p.stage, '')::text as stage, rq.subject, coalesce(et.key, '')::text as type_key, coalesce(rq.policy_id::text, '')::text as policy_id,
	st.reassigned_from, rb.display_name as reassigned_by, st.reassigned_at, st.reassign_reason, (st.approver_role_key is not null)::bool as by_role
from approval_steps st
join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
left join approval_policies p on p.tenant_id = rq.tenant_id and p.id = rq.policy_id
left join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id
left join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id
left join members rb on rb.tenant_id = st.tenant_id and rb.id = st.reassigned_by
where st.request_id = any(sqlc.arg(request_ids)::uuid[]);
