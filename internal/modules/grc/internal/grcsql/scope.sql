-- name: ScopeOrgUnit :one
select coalesce(code, '')::text as ref, name from org_units where id::text = sqlc.arg(target);

-- name: ScopeElement :one
select e.ref, e.title from elements e
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id where e.id::text = sqlc.arg(target);

-- name: RequirementDecisions :one
select coalesce(jsonb_agg(jsonb_build_object('scope', scope_kind, 'target', coalesce(target_element_id, target_org_unit_id)::text,
	'status', status, 'justification', coalesce(justification, '')) order by scope_kind, coalesce(target_element_id, target_org_unit_id)), '[]'::jsonb)::jsonb
from applicability where requirement_element_id is null and rule_key is null and requirement_id::text = sqlc.arg(requirement_id);

-- name: ControlDecisions :one
select coalesce(jsonb_agg(jsonb_build_object('scope', scope_kind, 'target', coalesce(target_element_id, target_org_unit_id)::text,
	'status', status, 'justification', coalesce(justification, '')) order by scope_kind, coalesce(target_element_id, target_org_unit_id)), '[]'::jsonb)::jsonb
from applicability where requirement_element_id is null and rule_key is null
and control_element_id = (select e.id from elements e join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id where e.id = element_ref_id(sqlc.arg(control_ref)));

-- name: RequirementLabel :one
select coalesce(f.name || ' ' || r.ref, r.ref)::text from requirements r join framework_versions v on v.id = r.version_id
join frameworks f on f.id = v.framework_id where r.id::text = sqlc.arg(requirement_id);

-- name: ControlTitle :one
select e.title from elements e join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id where e.id = element_ref_id(sqlc.arg(control_ref));

-- name: EvidenceDeadlines :many
select e.id::text as id, e.ref, e.title, x.valid_until,
    string_agg(distinct ce.ref, ', ' order by ce.ref) as refs,
    case when true then string_agg(distinct m.display_name, ', ' order by m.display_name) end as owner,
    case when count(distinct c.owner_id)=1 then min(c.owner_id::text) end as owner_id
from ext_evidence x
join elements e on e.tenant_id=x.tenant_id and e.id=x.element_id
join grc_evidence_controls g on g.tenant_id=x.tenant_id and g.evidence_element_id=x.element_id
join ext_control c on c.tenant_id=g.tenant_id and c.element_id=g.control_element_id
join elements ce on ce.tenant_id=c.tenant_id and ce.id=c.element_id
left join members m on m.tenant_id=c.tenant_id and m.id=c.owner_id
where x.status='valid' and x.valid_until is not null and e.deleted_at is null and ce.deleted_at is null
and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
and (ce.confidential_root_id is null or conf_viewer_ok(ce.confidential_root_id))
group by e.tenant_id,e.id,e.ref,e.title,x.valid_until;

-- name: RequirementDetailRow :one
select r.id, r.ref, coalesce(p.ref, '')::text as parent, r.kind, r.title, coalesce(r.body, '')::text as summary,
  (r.kind not in ('chapter','annex') and not exists (select 1 from requirements c where c.parent_id = r.id))::boolean as assessable,
  f.key as framework_key, f.name as framework_name, v.version as framework_version
from requirements r join framework_versions v on v.id = r.version_id join frameworks f on f.id = v.framework_id
left join requirements p on p.id = r.parent_id where r.id = sqlc.arg(id);

-- name: RiskControlIDs :many
select e.id::text from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'mitigates'
join elements e on e.tenant_id = r.tenant_id and e.id = r.source_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.type_id = (select id from element_types where key = sqlc.arg(control_type))
where r.target_id = sqlc.arg(risk_id) order by e.number;

-- name: RiskIncidents :many
select e.ref, e.title from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'materializes'
join elements e on e.tenant_id = r.tenant_id and e.id = r.source_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where r.target_id = sqlc.arg(risk_id) order by e.number;

-- name: RiskCVEs :many
select distinct f.cve, f.severity, ae.ref, x.number, x.status
from vuln_exceptions x join vuln_exception_findings vf on vf.tenant_id = x.tenant_id and vf.exception_id = x.id
join findings f on f.tenant_id = vf.tenant_id and f.id = vf.finding_id
join elements ae on ae.tenant_id = x.tenant_id and ae.id = x.application_id
join spaces sp on sp.tenant_id = ae.tenant_id and sp.id = ae.space_id
where x.risk_element_id = sqlc.arg(risk_id) and f.cve is not null order by x.number, f.cve limit 30;
