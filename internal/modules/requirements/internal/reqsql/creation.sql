-- name: RequirementStageForUpdate :one
select stage from ext_requirement where element_id = $1 for update;

-- name: RequirementStage :one
select stage from ext_requirement where element_id = $1;

-- name: SetRequirementStage :exec
update ext_requirement set stage = $2 where element_id = $1;

-- name: ExcludeRequirementCells :exec
update applicability set status = 'not_applicable', decided_by = sqlc.narg(decided_by), decided_at = now(), updated_at = now(),
	justification = coalesce((select nullif(a.added->>'comment', '') from activities a where a.element_id = sqlc.arg(element_id)::uuid and a.kind = 'state' order by a.id desc limit 1), justification)
where requirement_element_id = sqlc.arg(element_id)::uuid;

-- name: ReopenRequirementCells :exec
update applicability set status = 'applicable', progress = case when progress = 'verified' then progress else 'open' end,
	decided_by = sqlc.narg(decided_by), decided_at = now(), updated_at = now() where requirement_element_id = sqlc.arg(element_id)::uuid;

-- name: ReviewOutcome :one
select coalesce(outcome_polarity, '')::text as polarity, request_id, impact_id, coalesce(unit_id::text, '')::text as team_id
from ext_review where element_id = $1;

-- name: ReviewScope :one
select x.request_id, x.impact_id, x.project_id, x.work_package_id, coalesce(x.unit_id::text, '')::text as team_id,
       case when x.unit_id is null then coalesce(rt.area_key, '') else '' end::text as area, e.ref::text as ref
from ext_review x join review_types rt on rt.tenant_id = x.tenant_id and rt.id = x.review_type_id
join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = x.tenant_id and e.id = x.element_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id where x.element_id = $1;

-- name: ReviewPolarity :one
select coalesce(outcome_polarity, '')::text from ext_review where element_id = $1;

-- name: OriginRequest :one
select pr.request_id::text from project_requests pr where pr.project_id = $1 order by pr.created_at, pr.request_id limit 1;

-- name: AcceptedPrescriptions :many
select p.id::text as id, p.text, p.category from review_prescriptions p
where p.review_id = sqlc.arg(review_id)::uuid and p.status = 'accepted' and sqlc.arg(polarity)::text = 'conditional'
  and not exists (select 1 from ext_requirement r where r.prescription_id = p.id)
order by p.source desc, p.created_at, p.id;

-- name: ReviewRequirementProposals :many
select p.rule_key, p.title, p.text, p.category, p.method, coalesce(p.check_key, '')::text as check_key from review_requirement_proposals p
where p.review_id = $1
  and not exists (select 1 from ext_requirement r where r.review_id = p.review_id and r.origin = 'questionnaire' and r.rule_key = p.rule_key)
order by p.created_at, p.rule_key;

-- name: ReviewCatalogProposals :many
select p.catalog_key, p.baselines, p.items from review_catalog_proposals p
where p.review_id = $1 order by p.created_at, p.rule_key;

-- name: LockRequirementTarget :exec
select pg_advisory_xact_lock(hashtextextended($1, 11));

-- name: CatalogRequirementExists :one
select exists (select 1 from ext_requirement where origin = 'catalog' and coalesce(work_package_id, impact_id, project_id, request_id) = sqlc.arg(target)::uuid
	and catalog_key = sqlc.arg(catalog_key)::text and catalog_item_key = sqlc.arg(item_key)::text);

-- name: PrescriptionRequirementExists :one
select exists (select 1 from ext_requirement where prescription_id = sqlc.arg(prescription_id)::uuid);

-- name: QuestionnaireRequirementExists :one
select exists (select 1 from ext_requirement where origin = 'questionnaire' and review_id = sqlc.arg(review_id)::uuid and rule_key = sqlc.arg(rule_key)::text);

-- name: InsertRequirement :exec
insert into ext_requirement (tenant_id, element_id, request_id, impact_id, project_id, work_package_id, scope, origin, review_id, prescription_id,
	catalog_key, catalog_version, catalog_item_key, baseline_key, category, verification_method, verification_check, verification_criterion,
	verifier_unit_id, verifier_role, rule_key, verifier_area)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21);

-- name: AddProjectCells :exec
insert into applicability (tenant_id, id, requirement_element_id, project_id, target_element_id, status, progress)
select app_tenant(), gen_random_uuid(), sqlc.arg(requirement_id)::uuid, sqlc.arg(project_id)::uuid, x.element_id, 'applicable', 'open'
from ext_work_package x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.project_id = sqlc.arg(project_id)::uuid and coalesce(o.category, '') <> 'cancelled'
on conflict do nothing;

-- name: AddRequestCells :exec
insert into applicability (tenant_id, id, requirement_element_id, request_id, target_element_id, status, progress)
select app_tenant(), gen_random_uuid(), sqlc.arg(requirement_id)::uuid, sqlc.arg(request_id)::uuid, x.element_id, 'applicable', 'open'
from scope_impacts x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.request_id = sqlc.arg(request_id)::uuid and coalesce(o.category, '') <> 'cancelled'
on conflict do nothing;

-- name: AddOriginRelation :exec
insert into relations (tenant_id, id, type_id, source_id, target_id, created_by)
select app_tenant(), gen_random_uuid(), t.id, sqlc.arg(source_id)::uuid, sqlc.arg(target_id)::uuid, sqlc.narg(created_by)::uuid from relation_types t where t.key = sqlc.arg(key)::text on conflict do nothing;

-- name: AddCell :exec
insert into applicability (tenant_id, id, requirement_element_id, request_id, project_id, target_element_id, status, progress)
select app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(requirement_id)::uuid, sqlc.narg(request_id)::uuid, sqlc.narg(project_id)::uuid, sqlc.arg(target_id)::uuid,
       case when r.stage = 'not_applicable' then 'not_applicable' else 'applicable' end, 'open'
from ext_requirement r where r.element_id = sqlc.arg(requirement_id)::uuid
on conflict do nothing;

-- name: SyncImpactCells :execrows
insert into applicability (tenant_id, id, requirement_element_id, request_id, target_element_id, status, progress)
select app_tenant(), gen_random_uuid(), r.element_id, r.request_id, sqlc.arg(impact_id)::uuid,
       case when r.stage = 'not_applicable' then 'not_applicable' else 'applicable' end, 'open'
from ext_requirement r join elements e on e.tenant_id = r.tenant_id and e.id = r.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
where r.request_id = sqlc.arg(request_id)::uuid and r.scope = 'project' and r.project_id is null
on conflict do nothing;

-- name: ProcessVersionDefinition :one
select definition from process_versions where id = $1;

-- name: ActiveImpactIDs :many
select x.element_id::text from scope_impacts x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.request_id = $1 and coalesce(o.category, '') <> 'cancelled' order by e.number;

-- name: ActiveWorkPackageIDs :many
select x.element_id::text from ext_work_package x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.project_id = $1 and coalesce(o.category, '') <> 'cancelled' order by e.number;
