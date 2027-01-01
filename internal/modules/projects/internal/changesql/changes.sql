-- name: HasOpenChange :one
select exists (select 1 from ext_change_request x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
    where x.project_id = $1 and x.status in ('draft', 'pending') and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)));

-- name: HasBaseline :one
select exists (select 1 from plan_baselines where project_id = $1);

-- name: AffectedProjects :many
select e.id::text from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
    where e.id = $1 and t.key = $2 and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
    union select project_id::text from project_requests where request_id = $1 and carries_request_scope;

-- name: CreateChange :exec
insert into ext_change_request (tenant_id, element_id, project_id, origin, reason, baseline_id,
    proposal, deviations, budget_pct, tolerance_days, tolerance_budget_pct, proposed_end, current_target, proposed_budget_cents, current_budget_cents)
    values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14);

-- name: BlockChange :exec
update ext_change_request set blocked_code = $2, blocked_params = $3 where element_id = $1;

-- name: SubmitChange :exec
update ext_change_request set status = 'pending', approval_request_id = $2, blocked_code = null, blocked_params = null
    where element_id = $1;

-- name: ChangeProject :one
select project_id::text from ext_change_request where element_id = $1;

-- name: LockStatus :one
select status, origin, proposed_budget_cents, reason, removals from ext_change_request where element_id = $1 for update;

-- name: SetReason :exec
update ext_change_request set reason = $2 where element_id = $1;

-- name: LockChange :one
select status, approval_request_id from ext_change_request where element_id = $1 for update;

-- name: WithdrawChange :exec
update ext_change_request set status = 'withdrawn', decided_at = now() where element_id = $1;

-- name: CancelApproval :execrows
update approval_requests set status = 'cancelled', closed_at = now() where id = $1 and status = 'pending';

-- name: SkipSteps :exec
update approval_steps set decision = 'skipped' where request_id = $1 and decision = 'pending';

-- name: RefreshAssignees :exec
select approval_refresh_assignees(@request_id::uuid);

-- name: PendingChangeOf :one
select element_id from ext_change_request where approval_request_id = $1 and status = 'pending' for update;

-- name: LockOpenChange :one
select project_id, proposal, coalesce(proposed_end::timestamptz, null) as proposed_end, status, proposed_budget_cents
    from ext_change_request where element_id = $1 and status in ('draft', 'pending') for update;

-- name: SetDeadline :exec
update ext_project set deadline = $2 where element_id = $1;

-- name: DecideChange :exec
update ext_change_request set status = $2, new_baseline_id = $3,
    decided_at = case when $2 = 'draft' then null else now() end, approval_request_id = case when $2 = 'draft' then null else approval_request_id end
    where element_id = $1;

-- name: ListChanges :many
select e.id, e.ref::text as ref, e.title, coalesce(o.name, '') as state, coalesce(o.category, '') as state_category,
    x.status, x.origin, x.reason, b.number as baseline, nb.number as new_baseline, x.new_baseline_id, x.approval_request_id, x.blocked_code, x.blocked_params,
    x.deviations, x.budget_pct, x.tolerance_days, x.tolerance_budget_pct,
    to_char(e.created_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') as created_at, m.display_name,
    coalesce(to_char(x.decided_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), null) as decided_at,
    coalesce(to_char(x.proposed_end, 'YYYY-MM-DD'), null) as proposed_end,
    coalesce(to_char(x.current_target, 'YYYY-MM-DD'), null) as current_target,
    x.proposed_budget_cents, x.current_budget_cents
    from ext_change_request x
    join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
    join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
    left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
    left join plan_baselines b on b.tenant_id = x.tenant_id and b.id = x.baseline_id
    left join plan_baselines nb on nb.tenant_id = x.tenant_id and nb.id = x.new_baseline_id
    left join members m on m.tenant_id = e.tenant_id and m.id = e.reporter_id
    where x.project_id = @project_id and (@only_id::text = '' or x.element_id::text = @only_id::text)
    order by e.created_at desc, e.number desc;

-- name: DeviationItems :many
select e.id, e.ref::text as ref, e.title from elements e
    join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
    where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id in (select (d->>'id')::uuid from ext_change_request x, jsonb_array_elements(x.deviations) d where x.project_id = $1);
