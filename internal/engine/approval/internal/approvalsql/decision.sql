-- name: LockStepForDecision :one
select st.request_id::text as request_id, coalesce(rq.element_id::text, '')::text as element_id, rq.status, st.decision, st.ordinal,
	coalesce(rq.policy_id::text, '')::text as policy_id, rq.subject, coalesce(rq.requested_by::text, '')::text as requested_by, rq.stage,
	coalesce(st.mode, '')::text as mode, (st.approver_role_key is not null)::boolean as everyone
from approval_steps st join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
where st.id = $1 for update of st, rq;

-- name: ActiveOrdinal :one
select coalesce(min(ordinal), 0)::int from approval_steps where request_id = $1 and decision = 'pending';

-- name: MeetingAuthority :one
select exists (select 1 from approval_steps st
	join meetings m on m.tenant_id = st.tenant_id and m.id = sqlc.arg(meeting_id) and m.body_id = st.approver_body_id
	join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
	where st.id = sqlc.arg(step_id) and sqlc.arg(member_id)::uuid in (b.chair_id, b.secretary_id));

-- name: RecordDecision :exec
update approval_steps set decision = sqlc.arg(decision), comment = sqlc.narg(comment), conditions = sqlc.narg(conditions), decided_by = sqlc.arg(decided_by),
	decided_at = now(), meeting_id = sqlc.narg(meeting_id)
where id = sqlc.arg(step_id);

-- name: SkipPendingSteps :exec
update approval_steps set decision = 'skipped' where request_id = $1 and decision = 'pending';

-- name: SkipOtherAlternatives :exec
update approval_steps set decision = 'skipped' where request_id = sqlc.arg(request_id) and ordinal = sqlc.arg(ordinal) and id <> sqlc.arg(step_id) and decision = 'pending';

-- name: StepTally :one
select (count(*) filter (where decision = 'pending'))::bigint as pending, bool_or(decision = 'approved_with_conditions') as with_conditions
from approval_steps where request_id = $1;

-- name: CloseRequest :exec
update approval_requests set status = sqlc.arg(status), closed_at = now() where id = sqlc.arg(id);

-- name: ReopenRequest :exec
update approval_requests set status = 'pending', closed_at = null where id = $1;

-- name: HasLaterDecided :one
select exists (select 1 from approval_steps where request_id = sqlc.arg(request_id) and ordinal > sqlc.arg(ordinal)
	and decision not in ('pending', 'skipped'));

-- name: RestoreSkippedSteps :exec
update approval_steps set decision = 'pending' where request_id = sqlc.arg(request_id) and decision = 'skipped' and ordinal >= sqlc.arg(ordinal);

-- name: ClearStepDecision :exec
update approval_steps set decision = 'pending', comment = null, conditions = null, decided_by = null,
	decided_at = null, meeting_id = null where id = $1;

-- name: DeleteStepConditions :execrows
delete from approval_conditions where step_id = $1;

-- name: WithdrawRequest :one
select id::text as id, coalesce(element_id::text, '')::text as element_id, status, subject, stage, coalesce(requested_by::text, '')::text as requested_by
from approval_requests where id = $1;

-- name: WithdrawRequestLocked :one
select id::text as id, coalesce(element_id::text, '')::text as element_id, status, subject, stage, coalesce(requested_by::text, '')::text as requested_by
from approval_requests where id = $1 for update;

-- name: PendingAssignees :one
select
	coalesce(array_agg(distinct a.member_id::text) filter (where a.member_id is not null), '{}')::text[] as members,
	coalesce(array_agg(distinct a.group_id::text) filter (where a.group_id is not null), '{}')::text[] as groups,
	coalesce(array_agg(distinct a.body_id::text) filter (where a.body_id is not null), '{}')::text[] as bodies
from approval_step_assignees a
join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id
where st.request_id = $1 and st.decision = 'pending';

-- name: CancelRequest :exec
update approval_requests set status = 'cancelled', closed_at = now() where id = $1;

-- name: SkipPendingWithReason :exec
update approval_steps set decision = 'skipped', comment = sqlc.arg(reason) where request_id = sqlc.arg(request_id) and decision = 'pending';
