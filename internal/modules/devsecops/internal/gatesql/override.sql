-- name: ActiveOverride :one
select o.id, o.status, o.reason, o.expires_at, coalesce(m.display_name, '')::text as requested_by, o.decided_at,
		coalesce((select array_agg(distinct dm.display_name) from approval_steps st
			join members dm on dm.tenant_id = st.tenant_id and dm.id = st.decided_by
			where st.tenant_id = o.tenant_id and st.request_id = o.approval_request_id and st.decision in ('approved', 'approved_with_conditions')), '{}'::text[])::text[] as approved_by
from gate_overrides o join gate_decisions dg on dg.id=o.decision_id and dg.tenant_id=o.tenant_id and dg.override_scope=sqlc.arg(scope)::text left join members m on m.tenant_id = o.tenant_id and m.id = o.requested_by
where o.application_element_id = sqlc.arg(app_id) and o.environment = sqlc.arg(env) and o.status = 'approved' and o.expires_at > sqlc.arg(now)
  and (o.version is null or lower(o.version) = lower(sqlc.arg(version)::text))
  and (o.request_element_id is null or o.request_element_id = sqlc.narg(request_id)::uuid)
order by o.expires_at desc limit 1;

-- name: DecisionForOverride :one
select application_element_id, request_element_id, environment, coalesce(version, '')::text as version, outcome, mode, (override_scope is not null)::bool as scoped
from gate_decisions where id::text = $1;

-- name: PendingOverrideForDecision :one
select exists (select 1 from gate_overrides o join gate_decisions d on d.id=o.decision_id where o.application_element_id = sqlc.arg(app_id) and o.environment = sqlc.arg(env) and o.status='pending' and (o.decision_id::text=sqlc.arg(decision_id)::text or d.override_scope=(select override_scope from gate_decisions where id::text=sqlc.arg(decision_id)::text)));

-- name: InsertOverride :exec
insert into gate_overrides (tenant_id, id, decision_id, application_element_id, request_element_id, environment, version, reason, hours, requested_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(decision_id), sqlc.arg(application_id), sqlc.narg(request_id), sqlc.arg(environment), sqlc.narg(version), sqlc.arg(reason), sqlc.arg(hours), sqlc.narg(requested_by));

-- name: SetOverrideApproval :exec
update gate_overrides set approval_request_id = $2 where id = $1;

-- name: OverrideByApproval :one
select id, application_element_id, request_element_id, environment, hours from gate_overrides
where approval_request_id::text = sqlc.arg(request_id)::text for update;

-- name: DecideOverride :exec
update gate_overrides set status = sqlc.arg(status), decided_at = now(), expires_at = sqlc.narg(expires_at) where id = sqlc.arg(id);

-- name: OverrideForRevoke :one
select application_element_id, status, approval_request_id from gate_overrides where id::text = $1 for update;

-- name: RevokeOverrideRow :exec
update gate_overrides set status = 'revoked', decided_at = now() where id::text = $1;

-- name: CancelApprovalRequest :exec
update approval_requests set status = 'cancelled', closed_at = now() where id::text = $1 and status = 'pending';

-- name: SkipPendingApprovalSteps :exec
update approval_steps set decision = 'skipped' where request_id::text = $1 and decision = 'pending';

-- name: RefreshApprovalAssignees :exec
select approval_refresh_assignees(sqlc.arg(request_id)::uuid);
