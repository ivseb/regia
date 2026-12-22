-- name: CycleAcceptance :one
select s.acceptance_status, m.display_name as signed_by, s.acceptance_signed_at, s.acceptance_note, s.acceptance_request_id
			from test_sets s left join members m on m.tenant_id = s.tenant_id and m.id = s.acceptance_signed_by where s.id::text = $1;

-- name: PendingAcceptanceStep :one
select st.id::text from approval_steps st join approval_step_assignees x on x.step_id = st.id
					where st.request_id::text = sqlc.arg(request_id)::text and st.decision = 'pending' and (x.member_id = sqlc.arg(member_id)::uuid or sqlc.arg(is_admin)::bool)
					order by st.ordinal limit 1;

-- name: LockCycle :one
select id::text from test_sets where id::text = $1 for update;

-- name: CycleAcceptanceStatus :one
select acceptance_status from test_sets where id = $1;

-- name: MarkAcceptanceRequested :exec
update test_sets set acceptance_status = 'requested', acceptance_request_id = sqlc.arg(request_id)::uuid, acceptance_signed_by = null, acceptance_snapshot=null, acceptance_snapshot_at=null,
				acceptance_signed_at = null, acceptance_note = '', updated_at = now() where id = sqlc.arg(id)::uuid;

-- name: LockCycleOfRequest :one
select id::text as id, name, project_element_id from test_sets where acceptance_request_id::text = sqlc.arg(request_id)::text for update;

-- name: CycleHasSnapshot :one
select (acceptance_snapshot is not null)::bool from test_sets where id = $1;

-- name: SignCycle :exec
update test_sets set acceptance_status = 'signed', acceptance_signed_by = sqlc.narg(member_id)::uuid, acceptance_signed_at = now(),
				acceptance_note = left(sqlc.arg(note)::text, 4000), updated_at = now() where id = sqlc.arg(id)::uuid;

-- name: SetCycleAcceptance :exec
update test_sets set acceptance_status = sqlc.arg(status)::text, acceptance_signed_by = null, acceptance_signed_at = null,
				acceptance_note = left(sqlc.arg(note)::text, 4000), updated_at = now() where id = sqlc.arg(id)::uuid;

-- name: LockCycleForDecay :one
select acceptance_status, name, acceptance_request_id, project_element_id from test_sets where id::text = $1 for update;

-- name: CancelApprovalRequest :exec
update approval_requests set status = 'cancelled', closed_at = now() where id::text = $1 and status = 'pending';

-- name: SkipPendingApprovalSteps :exec
update approval_steps set decision = 'skipped' where request_id::text = $1 and decision = 'pending';

-- name: RefreshApprovalAssignees :exec
select approval_refresh_assignees(sqlc.arg(request_id)::uuid);

-- name: ResetCycleAcceptance :exec
update test_sets set acceptance_status = 'none', acceptance_signed_by = null, acceptance_signed_at = null,
			acceptance_note = '', updated_at = now() where id::text = $1;

-- name: DecayAnchor :one
select p.anchor_id::text from acceptance_targets t join acceptance_plans p on p.anchor_id=t.anchor_id
 where t.mandatory and t.cycle_id=sqlc.arg(cycle_id)::uuid and p.anchor_id<>t.cycle_id and num_nonnulls(p.final_body_id,p.final_member_id)>0 limit 1;

-- name: ItemCycle :one
select i.test_set_id::text as cycle_id, coalesce(c.ref, i.test_key)::text as key from test_set_items i
			left join elements c on c.tenant_id = i.tenant_id and c.id = i.test_case_id where i.id = $1;

-- name: CycleExitCriteria :one
select exit_criteria from test_sets where id::text = $1;

-- name: SuggestProjects :many
select distinct p.id::text as id, p.ref, p.title from ext_work_package w
				join elements p on p.tenant_id = w.tenant_id and p.id = w.project_id and p.deleted_at is null
					and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
				where w.application_id::text = sqlc.arg(application_id)::text limit 2;
