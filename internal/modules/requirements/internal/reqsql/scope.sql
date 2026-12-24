-- name: UpdateRequirementCriterion :exec
update ext_requirement set category = $2, verification_method = $3, verification_check = $4, verification_criterion = $5,
	verifier_unit_id = $6, verifier_role = $7, verifier_area = $8 where element_id = $1;

-- name: CellImpactOrWorkPackage :one
select coalesce(work_package_id, impact_id) from ext_requirement where element_id = $1;

-- name: RequirementImpactForUpdate :one
select impact_id from ext_requirement where element_id = $1 for update;

-- name: SameConfidentiality :one
select e.confidential_root_id is not distinct from p.confidential_root_id
from elements e, elements p where e.id = sqlc.arg(element_id)::uuid and p.id = sqlc.arg(parent_id)::uuid;

-- name: CountWorkedCells :one
select count(*)::int from applicability a
where a.requirement_element_id = sqlc.arg(requirement_id)::uuid and a.target_element_id <> sqlc.arg(impact_id)::uuid
  and (a.progress <> 'open' or a.status <> 'applicable' or a.exception_id is not null or a.implemented_by is not null
       or a.last_verification_id is not null
       or exists (select 1 from requirement_verifications v where v.requirement_id = a.requirement_element_id and v.impact_id = a.target_element_id));

-- name: DeleteOtherCells :exec
delete from applicability where requirement_element_id = sqlc.arg(requirement_id)::uuid and target_element_id <> sqlc.arg(impact_id)::uuid;

-- name: SetRequirementScope :exec
update ext_requirement set scope = $2, impact_id = sqlc.narg(impact_id)::uuid where element_id = $1;

-- name: SetElementParent :exec
update elements set parent_id = sqlc.arg(parent_id)::uuid where id = sqlc.arg(element_id)::uuid;

-- name: RequirementInfo :one
select x.element_id::text as id, e.ref::text as key, e.title, e.body_text as text, x.scope, x.origin, x.category, x.stage, coalesce(o.name, '')::text as phase,
       coalesce(x.request_id::text, '')::text as request_id, coalesce(re.ref, '')::text as request_key, coalesce(re.title, '')::text as request_title,
       (select ie.ref from elements ie join spaces ss on ss.tenant_id = ie.tenant_id and ss.id = ie.space_id where (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id)) and ie.id = coalesce(x.work_package_id, x.impact_id)) as impact_key,
       case when true then (select ap.title from elements ap where (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.id =
         coalesce((select xi.application_id from ext_impact xi where xi.element_id = x.impact_id), (select xw.application_id from ext_work_package xw where xw.element_id = x.work_package_id))) end as application,
       (select ve.ref from elements ve join spaces ss on ss.tenant_id = ve.tenant_id and ss.id = ve.space_id where (ve.confidential_root_id is null or conf_viewer_ok(ve.confidential_root_id)) and ve.id = x.review_id) as review_key,
       case when true then (select ve.title from elements ve where (ve.confidential_root_id is null or conf_viewer_ok(ve.confidential_root_id)) and ve.id = x.review_id) end as review_title,
       case when true then (select p.text from review_prescriptions p where p.id = x.prescription_id) end as prescription,
       x.catalog_key, case when true then (select c.name from requirement_catalogs c where c.key = x.catalog_key and c.version = x.catalog_version) end as catalog_name,
       x.catalog_version as catalog_ver, x.catalog_item_key as catalog_item, x.baseline_key,
       x.verification_method as method, x.verification_check as check, x.verification_criterion as criterion,
       case when t.id is null then aa.name else t.name end as verifier_team, case when t.id is null then aa.key else coalesce(t.code, t.id::text) end as verifier_team_k, x.verifier_role,
       (x.verifier_unit_id is null and x.verifier_role is null)::bool as verifier_unassigned,
       case when true then (select r.name from roles r where r.key = x.verifier_role) end as verifier_role_n,
       to_char(x.created_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')::text as created_at,
       x.project_id as project_id, pe.ref as project_key, pe.title as project_title, case when true then (select we.ref from elements we where we.id = x.work_package_id) end as work_package_key
from ext_requirement x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join elements re on (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id)) and re.tenant_id = x.tenant_id and re.id = x.request_id
left join elements pe on (pe.confidential_root_id is null or conf_viewer_ok(pe.confidential_root_id)) and pe.tenant_id = x.tenant_id and pe.id = x.project_id
left join org_units t on t.tenant_id = x.tenant_id and t.id = x.verifier_unit_id
left join advice_areas aa on aa.tenant_id = x.tenant_id and aa.key = x.verifier_area
where x.element_id = $1;
