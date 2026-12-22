-- name: DisputeOf :one
select x.dispute_at, bm.display_name as dispute_by, x.dispute_note, x.dispute_decided_at, dm.display_name as dispute_decided_by,
       x.dispute_decision, x.dispute_decision_note, x.dispute_previous_label
from ext_review x
left join members bm on bm.tenant_id = x.tenant_id and bm.id = x.dispute_by
left join members dm on dm.tenant_id = x.tenant_id and dm.id = x.dispute_decided_by
where x.element_id = $1;

-- name: DisputeAdmins :many
select m.id::text from members m
where m.status = 'active' and m.member_type = 'standard'
  and exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
	where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ro.permissions && array['*', 'tenant.admin']
	  and (ra.member_id = m.id or ra.group_id in (select member_groups(m.id))));

-- name: SubjectClosed :one
select coalesce((select resolved_at is not null from elements where id = $1), false)::bool as closed;

-- name: OpenDispute :exec
update ext_review set dispute_at = now(), dispute_by = sqlc.narg(dispute_by), dispute_note = $2 where element_id = $1;

-- name: DecideDispute :exec
update ext_review set dispute_decided_at = now(), dispute_decided_by = sqlc.narg(decided_by), dispute_decision = sqlc.arg(decision)::text,
  dispute_decision_note = sqlc.arg(decision_note), dispute_previous_label = sqlc.arg(previous_label), outcome = sqlc.arg(outcome)::text,
  outcome_label = sqlc.arg(outcome_label)::text, outcome_polarity = sqlc.arg(outcome_polarity)::text
where element_id = sqlc.arg(element_id);

-- name: LockRevisitReason :one
select revisit_reason from ext_review where element_id = $1 for update;

-- name: MarkRevisit :exec
update ext_review set revisit_at = coalesce(revisit_at, now()), revisit_reason = $2 where element_id = $1;

-- name: RevisitOf :one
select revisit_at, revisit_reason from ext_review where element_id = $1;

-- name: ClearRevisit :exec
update ext_review set revisit_at = null, revisit_cleared_at = now(), revisit_cleared_by = sqlc.narg(cleared_by), revisit_cleared_note = sqlc.arg(note)
where element_id = sqlc.arg(element_id);

-- name: ConcludedForElement :many
select x.element_id::text from ext_review x
where x.stage = 'concluded' and x.superseded_by is null
  and (x.project_id = sqlc.arg(subject)::uuid or x.work_package_id = sqlc.arg(subject)::uuid or x.request_id = sqlc.arg(subject)::uuid or x.impact_id = sqlc.arg(subject)::uuid)
order by x.element_id;

-- name: ConcludedForApplication :many
select x.element_id::text from ext_review x
where x.stage = 'concluded' and x.superseded_by is null
  and (exists (select 1 from ext_work_package w where w.element_id = x.work_package_id and w.application_id = sqlc.arg(application_id)::uuid)
       or exists (select 1 from ext_impact i where i.element_id = x.impact_id and i.application_id = sqlc.arg(application_id)::uuid))
order by x.element_id;

-- name: ImpactApplicationID :one
select application_id from ext_impact where element_id = $1;

-- name: WorkPackageApplicationID :one
select application_id from ext_work_package where element_id = $1;
