-- name: PendingAIProposals :many
select id::text as id, question_key, value, sources, reason, confidence, created_at
from questionnaire_ai_proposals where review_id = $1 and created_by = $2 and status = 'proposed' order by created_at, question_key;

-- name: SupersedeAIProposal :exec
update questionnaire_ai_proposals set status = 'superseded', decided_at = now()
where review_id = $1 and created_by = $2 and question_key = $3 and status = 'proposed';

-- name: InsertAIProposal :exec
insert into questionnaire_ai_proposals (tenant_id, review_id, question_key, value, sources, reason, confidence, created_by)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7);

-- name: LockAIProposal :one
select question_key, value from questionnaire_ai_proposals
where id::text = sqlc.arg(id)::text and review_id = $1 and created_by = $2 and status = 'proposed' for update;

-- name: DiscardAIProposal :exec
update questionnaire_ai_proposals set status = 'discarded', decided_at = now() where id::text = $1;

-- name: SetAIProposalStatus :exec
update questionnaire_ai_proposals set status = $2, decided_at = now() where id::text = $1;

-- name: ReviewedElementRef :one
select e.id, e.ref::text as key, e.title from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = $1;

-- name: ImpactAndApplicationRef :one
select e.id, e.ref::text as key, e.title, ap.id as application_id, ap.ref as application_key, ap.title as application_title
from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join ext_impact x on x.tenant_id = e.tenant_id and x.element_id = e.id
left join ext_work_package w on w.tenant_id = e.tenant_id and w.element_id = e.id
left join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = e.tenant_id and ap.id = coalesce(x.application_id, w.application_id)
left join spaces aps on aps.tenant_id = ap.tenant_id and aps.id = ap.space_id
where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = $1;

-- name: ApplicationProfile :one
select data_classification, criticality, hosting from ext_application where element_id = $1;

-- name: SimilarApplications :many
select a.element_id::text as id, (coalesce(a.hosting, '') = coalesce(sqlc.narg(hosting)::text, '') and sqlc.narg(hosting)::text is not null)::bool as same_hosting
from ext_application a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
where a.element_id <> sqlc.arg(application_id)::uuid and a.data_classification = sqlc.arg(data_classification)::text and a.criticality = sqlc.arg(criticality)::text
order by 2 desc, e.updated_at desc limit 40;

-- name: PastReviewsOfApplications :many
select x.element_id::text as id, e.ref::text as key, e.title, x.answers, q.key as template_key, x.template_id::text as template_id,
  coalesce(x.outcome_label, x.outcome, '')::text as outcome, x.decided_at, ap.id as application_id, ap.ref as application_key, ap.title as application_title
from ext_review x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join questionnaire_templates q on q.tenant_id = x.tenant_id and q.id = x.template_id
join ext_impact i on i.tenant_id = x.tenant_id and i.element_id = x.impact_id
join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = i.tenant_id and ap.id = i.application_id
join spaces aps on aps.tenant_id = ap.tenant_id and aps.id = ap.space_id
where i.application_id::text = any(sqlc.arg(applications)::text[]) and x.element_id <> sqlc.arg(self)::uuid and x.outcome is not null and x.decided_at is not null
order by x.decided_at desc limit sqlc.arg(max_rows)::int;
