-- name: RiskRegister :many
select x.element_id::text as id, e.ref::text as key, e.title, e.body_text as body, coalesce(o.name, '')::text as phase, coalesce(o.category, '')::text as phase_cat,
	x.matrix_id::text as matrix_id, x.inherent_likelihood as i_l, x.inherent_impact as i_i, x.residual_likelihood as r_l, x.residual_impact as r_i, x.treatment,
	x.category, x.treatment_plan as plan, x.treatment_due, x.review_due, x.acceptance_stage as acceptance, x.approval_request_id as approval_id,
	x.accepted_at, x.accepted_until, x.assessed_at, x.review_notice_sent_at as review_notice, x.treatment_notice_sent_at as treatment_notice, x.created_at, e.updated_at
from ext_risk x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where (sqlc.arg(all_visible)::boolean or element_involved(e.id, sqlc.narg(member)::uuid))
order by coalesce(x.residual_score, x.inherent_score, 0) desc, e.number desc, e.id;

-- name: RiskPhaseOrder :many
-- Le fasi usate dai rischi, nell'ordine del processo.
select o.name from ext_risk x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null
join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
group by o.name order by min(o.ordinal), o.name;

-- name: LinkableRisks :many
select e.id::text as id, coalesce(e.ref, '')::text as key, e.title from ext_risk x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and not e.is_draft
  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where coalesce(o.category, '') not in ('done', 'cancelled')
  and (sqlc.arg(search)::text = '' or e.title ilike '%' || sqlc.arg(search)::text || '%' or e.ref ilike sqlc.arg(search)::text || '%')
  and (cardinality(sqlc.arg(ids)::text[]) = 0 or e.id::text = any(sqlc.arg(ids)::text[]))
order by e.title limit sqlc.arg(max_rows)::int;

-- name: RiskTargets :many
select r.source_id::text as risk_id, e.title, e.id::text as id, coalesce(e.ref, '')::text as key from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = $1
join elements e on e.tenant_id = r.tenant_id and e.id = r.target_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join ext_risk x on x.tenant_id = r.tenant_id and x.element_id = r.source_id order by e.title;

-- name: ControlCounts :many
select r.target_id::text as risk_id, count(*) from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = $1 group by 1;

-- name: RiskOwners :many
select sh.element_id::text as risk_id, sh.member_id, case when true then coalesce(m.display_name, g.name) end as name from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = sqlc.arg(role_key)::text
left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id;

-- name: HeatmapRisks :many
select e.ref::text as key, x.inherent_likelihood as i_l, x.inherent_impact as i_i, x.residual_likelihood as r_l, x.residual_impact as r_i
from ext_risk x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.matrix_id = $1 and coalesce(o.category, '') not in ('done', 'cancelled') order by e.number;
