-- name: RegisteredLinks :many
select l.id::text as id, l.action, l.target_ref, l.target_label, coalesce(o.name, '')::text as status, coalesce(e.ref, '')::text as element_key, l.created_at, m.display_name
from problem_links l
left join elements e on e.tenant_id = l.tenant_id and e.id = l.target_element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join members m on m.tenant_id = l.tenant_id and m.id = l.created_by
where l.source_kind = sqlc.arg(kind) and l.source_ref = sqlc.arg(ref) order by l.created_at;

-- name: FindingDerivedLinks :many
select x.id::text as id, 'exception'::text as action, ('EV-' || x.number)::text as ref, x.reason as label, x.status, ''::text as url, x.requested_at as at, m.display_name as by
from vuln_exceptions x join vuln_exception_findings vf on vf.tenant_id = x.tenant_id and vf.exception_id = x.id
left join members m on m.tenant_id = x.tenant_id and m.id = x.requested_by
where vf.finding_id::text = sqlc.arg(finding_id)::text;

-- name: GateDerivedLinks :many
select o.id::text as id, 'override'::text as action, 'override'::text as ref, o.reason as label, o.status, ''::text as url, o.requested_at as at, m.display_name as by
from gate_overrides o left join members m on m.tenant_id = o.tenant_id and m.id = o.requested_by
where o.decision_id::text = sqlc.arg(decision_id)::text;

-- name: RequirementDerivedLinks :many
select e.element_id::text as id, 'exception'::text as action, coalesce(el.ref, '')::text as ref, el.title as label, e.stage as status, ''::text as url, e.created_at as at, m.display_name as by
from ext_exception e join elements el on el.tenant_id = e.tenant_id and el.id = e.element_id and el.deleted_at is null and (el.confidential_root_id is null or conf_viewer_ok(el.confidential_root_id))
join spaces sp on sp.tenant_id = el.tenant_id and sp.id = el.space_id
left join members m on m.tenant_id = e.tenant_id and m.id = e.requested_by
join elements rq on (rq.confidential_root_id is null or conf_viewer_ok(rq.confidential_root_id)) and rq.tenant_id = e.tenant_id and rq.id = e.requirement_id
join spaces rs on rs.tenant_id = rq.tenant_id and rs.id = rq.space_id
where rq.id = (select element_ref_id(sqlc.arg(ref)::text)) or rq.id::text = sqlc.arg(ref)::text;

-- name: AdherenceDerivedLinks :many
select a.id::text as id, 'adoption_pr'::text as action, a.pr_url as ref, a.title as label, a.state as status, a.pr_url as url, a.created_at as at, m.display_name as by
from pipeline_adoptions a left join members m on m.tenant_id = a.tenant_id and m.id = a.created_by
where a.application_element_id::text = sqlc.arg(app_id)::text;

-- name: LinkOrigins :many
select l.id::text as id, l.source_kind, l.source_ref, l.source_label, l.created_at, m.display_name,
  a.id as app_id, coalesce(a.ref, '')::text as app_key, a.title as app_title
from problem_links l left join members m on m.tenant_id = l.tenant_id and m.id = l.created_by
left join elements a on a.tenant_id = l.tenant_id and a.id = l.application_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
left join spaces sp on sp.tenant_id = a.tenant_id and sp.id = a.space_id
where l.target_element_id = sqlc.arg(element_id)::uuid order by l.created_at;
