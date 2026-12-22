-- name: SectestCells :many
select x.element_id::text as requirement_id, re.ref::text as requirement_key, re.title, c.target_element_id::text as impact_id, ie.ref::text as impact_key,
       coalesce(coalesce(xi.application_id, xw.application_id)::text, '')::text as application_id,
       coalesce(nullif(ax.code, ''), ap.ref, '')::text as application_code, c.progress::text as progress, c.implemented_by,
       coalesce(lv.outcome, '')::text as last_outcome, coalesce(lv.evidence_element_id::text, '')::text as last_evidence, coalesce(lv.note, '')::text as last_note
from ext_requirement x
join elements re on re.tenant_id = x.tenant_id and re.id = x.element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
join applicability c on c.tenant_id = x.tenant_id and c.requirement_element_id = x.element_id
left join ext_impact xi on xi.tenant_id = c.tenant_id and xi.element_id = c.target_element_id
left join ext_work_package xw on xw.tenant_id = c.tenant_id and xw.element_id = c.target_element_id
join elements ie on ie.tenant_id = c.tenant_id and ie.id = c.target_element_id and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id))
left join options io on io.tenant_id = ie.tenant_id and io.id = ie.state_id
left join elements ap on ap.tenant_id = c.tenant_id and ap.id = coalesce(xi.application_id, xw.application_id)
left join ext_application ax on ax.tenant_id = ap.tenant_id and ax.element_id = ap.id
left join requirement_verifications lv on lv.tenant_id = c.tenant_id and lv.id = c.last_verification_id
where x.verification_method = any(sqlc.arg(methods)::text[])
  and x.stage not in ('proposed', 'not_applicable')
  and coalesce(c.status, '') <> 'not_applicable' and c.progress in ('open', 'to_verify')
  and coalesce(io.category, '') not in ('done', 'cancelled')
  and ((sqlc.arg(project)::text <> '' and xw.project_id::text = sqlc.arg(project)::text) or coalesce(xi.application_id, xw.application_id) = any(sqlc.arg(apps)::uuid[]))
order by re.number, ie.number;

-- name: SectestCellsForUpdate :many
select x.element_id::text as requirement_id, re.ref::text as requirement_key, re.title, c.target_element_id::text as impact_id, ie.ref::text as impact_key,
       coalesce(coalesce(xi.application_id, xw.application_id)::text, '')::text as application_id,
       coalesce(nullif(ax.code, ''), ap.ref, '')::text as application_code, c.progress::text as progress, c.implemented_by,
       coalesce(lv.outcome, '')::text as last_outcome, coalesce(lv.evidence_element_id::text, '')::text as last_evidence, coalesce(lv.note, '')::text as last_note
from ext_requirement x
join elements re on re.tenant_id = x.tenant_id and re.id = x.element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
join applicability c on c.tenant_id = x.tenant_id and c.requirement_element_id = x.element_id
left join ext_impact xi on xi.tenant_id = c.tenant_id and xi.element_id = c.target_element_id
left join ext_work_package xw on xw.tenant_id = c.tenant_id and xw.element_id = c.target_element_id
join elements ie on ie.tenant_id = c.tenant_id and ie.id = c.target_element_id and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id))
left join options io on io.tenant_id = ie.tenant_id and io.id = ie.state_id
left join elements ap on ap.tenant_id = c.tenant_id and ap.id = coalesce(xi.application_id, xw.application_id)
left join ext_application ax on ax.tenant_id = ap.tenant_id and ax.element_id = ap.id
left join requirement_verifications lv on lv.tenant_id = c.tenant_id and lv.id = c.last_verification_id
where x.verification_method = any(sqlc.arg(methods)::text[])
  and x.stage not in ('proposed', 'not_applicable')
  and coalesce(c.status, '') <> 'not_applicable' and c.progress in ('open', 'to_verify')
  and coalesce(io.category, '') not in ('done', 'cancelled')
  and ((sqlc.arg(project)::text <> '' and xw.project_id::text = sqlc.arg(project)::text) or coalesce(xi.application_id, xw.application_id) = any(sqlc.arg(apps)::uuid[]))
order by re.number, ie.number
for update of c;

-- name: SectestInfo :one
select kind, stage, outcome, project_element_id, application_ids::text[] as application_ids, external_ref from ext_security_test where element_id = $1;

-- name: SectestOpenFindings :many
select r.id::text as requirement_id, f.cve::text as cve, coalesce(f.application_element_id::text, '')::text as application_id from findings f, unnest(f.requirement_ids) r(id)
where f.security_test_element_id = sqlc.arg(test_id)::uuid and f.stage in ('open', 'taken', 'in_progress');
