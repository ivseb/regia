-- name: ItemCorrections :many
select c.element_id::text as element_id, c.kind, c.from_outcome, c.from_note, c.from_conditions, c.outcome, c.note, c.conditions,
       c.reason, mb.display_name as by, c.created_at as at
from meeting_decision_corrections c left join members mb on mb.tenant_id = c.tenant_id and mb.id = c.created_by
where c.meeting_id = sqlc.arg(meeting_id) order by c.created_at, c.id;

-- name: LockItemDecision :one
select outcome, note, conditions, step_id from meeting_items where meeting_id = sqlc.arg(meeting_id) and element_id = sqlc.arg(element_id) for update;

-- name: LastCorrectionStep :one
select step_id from meeting_decision_corrections where meeting_id = sqlc.arg(meeting_id) and element_id = sqlc.arg(element_id)
order by created_at desc, id desc limit 1;

-- name: OpenBodyStep :one
select st.id::text from approval_steps st
join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.status = 'pending'
where rq.element_id = sqlc.arg(element_id) and st.approver_body_id = sqlc.arg(body_id) and st.decision = 'pending'
order by st.ordinal limit 1;

-- name: SetItemDecision :exec
update meeting_items set outcome = sqlc.arg(outcome), note = sqlc.narg(note), conditions = sqlc.narg(conditions), decided_by = sqlc.arg(decided_by)::uuid, decided_at = now(), step_id = sqlc.narg(step_id)
where meeting_id = sqlc.arg(meeting_id) and element_id = sqlc.arg(element_id);

-- name: AddCorrection :exec
insert into meeting_decision_corrections (tenant_id, meeting_id, element_id, kind, from_outcome, from_note, from_conditions,
outcome, note, conditions, reason, step_id, created_by) values (app_tenant(), sqlc.arg(meeting_id), sqlc.arg(element_id), sqlc.arg(kind), sqlc.arg(from_outcome), sqlc.narg(from_note), sqlc.narg(from_conditions),
sqlc.arg(outcome), sqlc.narg(note), sqlc.narg(conditions), sqlc.arg(reason), sqlc.narg(step_id), sqlc.narg(created_by)::uuid);

-- name: UndecidedItemElements :many
select element_id::text from meeting_items where meeting_id = sqlc.arg(meeting_id) and outcome is null;
