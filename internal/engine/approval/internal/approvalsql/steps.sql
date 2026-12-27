-- name: StepAsked :one
select m.display_name, coalesce(m.email, '')::text as email, rq.requested_at from approval_requests rq
join members m on m.tenant_id = rq.tenant_id and m.id = rq.requested_by
where rq.id::text = sqlc.arg(request_id)::text and m.id::text <> sqlc.arg(member_id)::text;

-- name: StepDecided :one
select st.decision, coalesce(m.display_name, '')::text as decided_by_name, st.decided_at, coalesce(st.comment, '')::text as note,
       (st.decided_by is not null and st.decided_by::text = sqlc.arg(member_id)::text)::boolean as mine
from approval_steps st left join members m on m.tenant_id = st.tenant_id and m.id = st.decided_by
where st.id = sqlc.arg(step_id) and st.decision <> 'pending';

-- name: StepRequest :one
select st.request_id::text as request_id, rq.subject, coalesce(rq.requested_by::text, '')::text as requested_by, coalesce(st.decided_by::text, '')::text as decided_by
from approval_steps st join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
where st.id = $1;

-- name: DecidingStepState :one
select st.request_id::text as request_id, rq.subject, rq.status, st.decision
from approval_steps st join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
where st.id = $1;

-- name: IsBodyChairOrSecretary :one
select exists (select 1 from approval_steps st
	join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id
	where st.id = sqlc.arg(step_id) and sqlc.narg(member_id)::uuid in (b.chair_id, b.secretary_id));

-- name: CountPendingSteps :one
select count(*) from approval_steps where request_id = $1 and decision = 'pending';

-- name: PendingStepIDs :many
select id::text from approval_steps where request_id = $1 and decision = 'pending';

-- name: IsInBody :one
select exists (select 1 from approval_steps st
	join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id
	where st.id = sqlc.arg(step_id) and (sqlc.arg(member_id)::uuid in (b.chair_id, b.secretary_id)
	   or exists (select 1 from body_effective_members(b.id) bm where bm.member_id = sqlc.arg(member_id)::uuid)));

-- name: StageCurrent :one
select version, rules from approval_policies where stage = $1 and active order by type_id nulls last limit 1;

-- name: PolicyName :one
select name from approval_policies where id::text = $1;

-- name: PolicyCurrentVersion :one
select version from approval_policies where id = sqlc.arg(id)::uuid;

-- name: ActiveStagePolicy :one
select id::text as id, rules from approval_policies where stage = $1 and active order by type_id nulls last limit 1;

-- name: PolicyForStage :one
select id, rules from approval_policies
where active and stage = sqlc.arg(stage) and (type_id = sqlc.arg(type_id)::uuid or type_id is null)
order by type_id nulls last limit 1;

-- name: RoleName :one
select name from roles where 'object' = any(scopes) and key = sqlc.arg(key)::text;

-- name: ResolveBodyByKind :one
select id::text from governance_bodies where kind = $1 and not archived order by lower(name), id limit 1;

-- name: ResolveBodyByID :one
select id::text from governance_bodies where id::text = $1 and not archived;

-- name: CountBodiesByKind :one
select count(*) from governance_bodies where kind = $1 and not archived;

-- name: CountBodiesByID :one
select count(*) from governance_bodies where id::text = $1 and not archived;

-- name: AmbiguousBodies :many
select kind, id::text as id, name from governance_bodies b
where kind = any(sqlc.arg(kinds)::text[]) and not archived
  and (select count(*) from governance_bodies o where o.kind = b.kind and not o.archived) > 1
order by kind, lower(name), id;

-- name: BodyName :one
select name from governance_bodies where id::text = $1;

-- name: OpenerMaySign :one
select request_opener_may_sign()::boolean;

-- name: ActiveStepsOfBarredOpeners :many
select st.id::text as step_id, st.request_id::text as request_id, b.member_id::text as opener_id
from unnest(sqlc.arg(request_ids)::uuid[]) as r(id)
cross join lateral approval_requesters_barred(r.id) b
join approval_steps st on st.request_id = r.id and st.decision = 'pending'
  and st.ordinal = (select min(o.ordinal) from approval_steps o where o.request_id = r.id and o.decision = 'pending')
where b.why = 'opened' and (select count(*) from members where status = 'active') > 1;

-- name: CountActiveMembers :one
select count(*) from members where status = 'active';
