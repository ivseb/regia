-- name: ListDPIAs :many
select d.id::text as id, d.treatment_id::text as treatment_id, t.name as treatment, d.status,
  (select count(*) from privacy_dpia_risks r where r.dpia_id = d.id)::int as risks,
  (select count(*) from privacy_dpia_controls c where c.dpia_id = d.id)::int as controls,
  (d.review_id is not null)::bool as has_review, d.updated_at
from privacy_dpias d join privacy_treatments t on t.tenant_id = d.tenant_id and t.id = d.treatment_id
order by d.updated_at desc, d.id;

-- name: DPIAByTreatment :one
select d.id::text as id, d.treatment_id::text as treatment_id, t.name as treatment, d.status, d.description, d.necessity, d.risk_assessment, d.dpo_opinion,
  d.review_id, d.submitted_at, d.approved_at, m.display_name as approved_by, d.updated_at
from privacy_dpias d join privacy_treatments t on t.tenant_id = d.tenant_id and t.id = d.treatment_id
left join members m on m.tenant_id = d.tenant_id and m.id = d.approved_by
where d.treatment_id = sqlc.arg(treatment_id);

-- name: DPIARisks :many
select e.id::text as id, coalesce(e.ref, '') as ref, e.title, coalesce(o.name, '') as state
from privacy_dpia_risks p join elements e on e.tenant_id = p.tenant_id and e.id = p.risk_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where p.dpia_id = sqlc.arg(dpia_id) order by e.title;

-- name: DPIAControls :many
select e.id::text as id, coalesce(e.ref, '') as ref, e.title, coalesce(o.name, '') as state, coalesce(c.effectiveness, 'not_assessed')::text as detail
from privacy_dpia_controls p join elements e on e.tenant_id = p.tenant_id and e.id = p.control_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join ext_control c on c.tenant_id = e.tenant_id and c.element_id = e.id
where p.dpia_id = sqlc.arg(dpia_id) order by e.title;

-- name: DPIAReviewChoices :many
-- Le valutazioni «DPIA» del questionario tra cui scegliere.
select e.id::text as id, coalesce(e.ref, '') as key, r.title as request, rt.name as type, x.stage, x.outcome_label as outcome, x.outcome_polarity as polarity
from ext_review x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join elements r on r.tenant_id = x.tenant_id and r.id = x.request_id
join review_types rt on rt.tenant_id = x.tenant_id and rt.id = x.review_type_id
where x.superseded_by is null and x.stage <> 'cancelled' and (rt.key like 'dpia%' or rt.template_key like 'dpia%')
order by e.created_at desc limit 50;

-- name: DPIAReviewByID :one
select e.id::text as id, coalesce(e.ref, '') as key, r.title as request, rt.name as type, x.stage, x.outcome_label as outcome, x.outcome_polarity as polarity
from ext_review x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join elements r on r.tenant_id = x.tenant_id and r.id = x.request_id
join review_types rt on rt.tenant_id = x.tenant_id and rt.id = x.review_type_id
where e.id = sqlc.arg(id);

-- name: ReviewExists :one
select exists (select 1 from ext_review where element_id = sqlc.arg(id));

-- name: DPIAForUpdate :one
select id::text as id, status from privacy_dpias where treatment_id = sqlc.arg(treatment_id) for update;

-- name: CreateDPIA :exec
insert into privacy_dpias (tenant_id, id, treatment_id, created_by) values (app_tenant(), sqlc.arg(id), sqlc.arg(treatment_id), sqlc.narg(created_by));

-- name: UpdateDPIAContent :exec
update privacy_dpias set description = sqlc.arg(description), necessity = sqlc.arg(necessity), risk_assessment = sqlc.arg(risk_assessment),
  dpo_opinion = sqlc.arg(dpo_opinion), review_id = sqlc.narg(review_id), updated_at = now()
where id = sqlc.arg(id);

-- name: ClearDPIARisks :exec
delete from privacy_dpia_risks where dpia_id = sqlc.arg(dpia_id);

-- name: ClearDPIAControls :exec
delete from privacy_dpia_controls where dpia_id = sqlc.arg(dpia_id);

-- name: LinkDPIARisks :exec
insert into privacy_dpia_risks (tenant_id, dpia_id, risk_id) select app_tenant(), sqlc.arg(dpia_id), r from unnest(sqlc.arg(risk_ids)::uuid[]) r;

-- name: LinkDPIAControls :exec
insert into privacy_dpia_controls (tenant_id, dpia_id, control_id) select app_tenant(), sqlc.arg(dpia_id), c from unnest(sqlc.arg(control_ids)::uuid[]) c;

-- name: DPIAForTransition :one
select id::text as id, status, description, risk_assessment, dpo_opinion from privacy_dpias where treatment_id = sqlc.arg(treatment_id) for update;

-- name: SubmitDPIA :exec
update privacy_dpias set status = 'in_review', submitted_at = now(), updated_at = now() where id = sqlc.arg(id);

-- name: ApproveDPIA :exec
update privacy_dpias set status = 'approved', approved_at = now(), approved_by = sqlc.narg(member_id), updated_at = now() where id = sqlc.arg(id);

-- name: ReturnDPIAToDraft :exec
update privacy_dpias set status = 'draft', updated_at = now() where id = sqlc.arg(id);

-- name: ReopenDPIA :exec
update privacy_dpias set status = 'in_review', approved_at = null, approved_by = null, updated_at = now() where id = sqlc.arg(id);
