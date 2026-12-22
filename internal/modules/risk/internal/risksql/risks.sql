-- name: RiskByElement :one
select x.element_id::text as id, e.ref::text as key, e.title, e.body_text as body, coalesce(o.name, '')::text as phase, coalesce(o.category, '')::text as phase_cat,
	x.matrix_id::text as matrix_id, x.inherent_likelihood as i_l, x.inherent_impact as i_i, x.residual_likelihood as r_l, x.residual_impact as r_i, x.treatment,
	x.category, x.treatment_plan as plan, x.treatment_due, x.review_due, x.acceptance_stage as acceptance, x.approval_request_id as approval_id,
	x.accepted_at, x.accepted_until, x.assessed_at, x.review_notice_sent_at as review_notice, x.treatment_notice_sent_at as treatment_notice, x.created_at, e.updated_at
from ext_risk x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.element_id = $1;

-- name: RiskByElementForUpdate :one
select x.element_id::text as id, e.ref::text as key, e.title, e.body_text as body, coalesce(o.name, '')::text as phase, coalesce(o.category, '')::text as phase_cat,
	x.matrix_id::text as matrix_id, x.inherent_likelihood as i_l, x.inherent_impact as i_i, x.residual_likelihood as r_l, x.residual_impact as r_i, x.treatment,
	x.category, x.treatment_plan as plan, x.treatment_due, x.review_due, x.acceptance_stage as acceptance, x.approval_request_id as approval_id,
	x.accepted_at, x.accepted_until, x.assessed_at, x.review_notice_sent_at as review_notice, x.treatment_notice_sent_at as treatment_notice, x.created_at, e.updated_at
from ext_risk x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.element_id = $1 for update of x;

-- name: InsertRisk :exec
insert into ext_risk (tenant_id, element_id, matrix_id) values (app_tenant(), $1, $2);

-- name: UpdateRiskAssessment :exec
update ext_risk set inherent_likelihood = sqlc.narg(inherent_likelihood), inherent_impact = sqlc.narg(inherent_impact),
	residual_likelihood = sqlc.narg(residual_likelihood), residual_impact = sqlc.narg(residual_impact),
	inherent_score = sqlc.narg(inherent_score), residual_score = sqlc.narg(residual_score), treatment = sqlc.narg(treatment),
	category = sqlc.arg(category), treatment_plan = sqlc.arg(treatment_plan), treatment_due = sqlc.narg(treatment_due), review_due = sqlc.narg(review_due),
	assessed_at = case when sqlc.arg(assessed)::boolean then now() else assessed_at end,
	treatment_notice_sent_at = case when sqlc.arg(treatment_due_changed)::boolean then null else treatment_notice_sent_at end,
	review_notice_sent_at = case when sqlc.arg(review_due_changed)::boolean then null else review_notice_sent_at end
where element_id = sqlc.arg(element_id);

-- name: ResetRiskMatrix :exec
update ext_risk set matrix_id = $2, inherent_likelihood = null, inherent_impact = null, residual_likelihood = null,
	residual_impact = null, inherent_score = null, residual_score = null where element_id = $1;

-- name: RequestRiskAcceptance :exec
update ext_risk set accepted_until = $2, treatment = 'accept' where element_id = $1;

-- name: MarkAcceptancePending :exec
update ext_risk set acceptance_stage = 'pending', approval_request_id = $2, accepted_until = $3, treatment = 'accept'
where element_id = $1;

-- name: MarkRiskAccepted :exec
update ext_risk set acceptance_stage = 'accepted', accepted_at = now(), review_due = coalesce(review_due, accepted_until)
where element_id = $1;

-- name: SetAcceptanceStage :exec
update ext_risk set acceptance_stage = $2, approval_request_id = null where element_id = $1;

-- name: ApprovalRequestElement :one
select element_id::text from approval_requests where id = $1;

-- name: ProcessDefinition :one
select definition from process_versions where id = $1;
