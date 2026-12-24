-- Le espressioni ripetono lo stato di cella, «ha una cella», «pertinente» e «deroga scaduta» di cellRow (coverage.go).
-- name: RequirementAggregates :many
select g.rid::text as id, re.ref::text as key, re.title, g.scope, g.category, g.stage, coalesce(ro.name, '')::text as phase, g.origin, g.method,
       g.visible, g.worst, g.present, g.cells, g.worst_cell, g.expired
from (
	select x.tenant_id, x.element_id as rid, x.scope, x.category, x.stage, x.origin, x.verification_method as method,
	       (count(*) filter (where (c.id is not null and c.target_element_id = any(sqlc.arg(visible_ids)::uuid[])) and a.st <> 'not_applicable'))::int as visible,
	       (coalesce(min(b.rk) filter (where (c.id is not null and c.target_element_id = any(sqlc.arg(visible_ids)::uuid[])) and a.st <> 'not_applicable'), -1))::int as worst,
	       coalesce(array_agg(distinct a.st) filter (where (c.id is not null and c.target_element_id = any(sqlc.arg(visible_ids)::uuid[]))), '{}')::text[] as present,
	       (count(*) filter (where (c.id is not null and coalesce(c.status, '') <> 'not_applicable' and x.stage <> 'not_applicable')))::int as cells,
	       (coalesce(min(b.rk) filter (where (c.id is not null and coalesce(c.status, '') <> 'not_applicable' and x.stage <> 'not_applicable')), -1))::int as worst_cell,
	       coalesce(bool_or((c.exception_id is not null and coalesce(c.progress, '') <> 'verified' and (ex.stage = 'expired'
		or (ex.stage = 'approved' and ex.expires_on is not null and ex.expires_on < sqlc.arg(today)::date)))) filter (where (c.id is not null and coalesce(c.status, '') <> 'not_applicable' and x.stage <> 'not_applicable')), false)::bool as expired
	from ext_requirement x
	left join applicability c on c.tenant_id = x.tenant_id and c.requirement_element_id = x.element_id
	                         and c.target_element_id = any(sqlc.arg(live_ids)::uuid[])
	left join ext_exception ex on ex.tenant_id = c.tenant_id and ex.element_id = c.exception_id
	cross join lateral (select case when c.status = 'not_applicable' or x.stage = 'not_applicable' then 'not_applicable'
		when c.progress = 'verified' then 'verified'
		when c.progress = 'waived' and ex.stage = 'approved' and ex.expires_on >= sqlc.arg(today)::date then 'waived'
		when c.progress = 'to_verify' then 'to_verify'
		when x.stage = 'proposed' then 'proposed' else 'open' end as st) a
	cross join lateral (select case a.st when 'proposed' then 0 when 'open' then 1 when 'to_verify' then 2 when 'waived' then 3 when 'verified' then 4 else 5 end as rk) b
	where x.request_id = sqlc.arg(request_id)::uuid and x.project_id is null
	group by x.tenant_id, x.element_id
) g
join elements re on re.tenant_id = g.tenant_id and re.id = g.rid and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
left join options ro on ro.tenant_id = re.tenant_id and ro.id = re.state_id
order by g.scope desc, re.number;

-- name: MatrixImpactColumns :many
select e.id::text as impact_id, e.ref::text as impact_key, ap.title as application, coalesce(t.name, '')::text as team, coalesce(o.name, '')::text as phase
from scope_impacts x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
left join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
where x.request_id = $1 and coalesce(o.category, '') <> 'cancelled' order by e.number;

-- name: MatrixWorkPackageColumns :many
select e.id::text as impact_id, e.ref::text as impact_key, coalesce(ap.title, e.title)::text as application, coalesce(t.name, '')::text as team, coalesce(o.name, '')::text as phase
from ext_work_package x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
left join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
where x.project_id = $1 and coalesce(o.category, '') <> 'cancelled' order by e.number;

-- name: RequirementFacts :one
select stage, scope, origin, category, verification_method from ext_requirement where element_id = $1;

-- name: UnappliedRequirements :one
select count(*)::int from ext_requirement r
join elements e on e.tenant_id = r.tenant_id and e.id = r.element_id and e.deleted_at is null
where (r.request_id = sqlc.arg(request_id)::uuid or r.project_id in (select pr.project_id from project_requests pr where pr.request_id = sqlc.arg(request_id)::uuid))
  and r.stage not in ('waived', 'not_applicable')
  and not exists (select 1 from applicability a where a.tenant_id = r.tenant_id and a.requirement_element_id = r.element_id);

-- name: GateApplication :one
select e.id::text as id, e.ref::text as key, coalesce(a.code, '')::text as code, e.title
from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'application'
left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and (lower(a.code) = lower(sqlc.arg(ref)::text) or e.id::text = sqlc.arg(ref)::text or e.id = (select element_ref_id(sqlc.arg(ref)::text)))
limit 1;

-- name: GateImpactsOfRequest :many
select ie.id::text from scope_impacts x
join elements ie on ie.tenant_id = x.tenant_id and ie.id = x.element_id and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id))
left join options io on io.tenant_id = ie.tenant_id and io.id = ie.state_id
join elements re on re.tenant_id = x.tenant_id and re.id = x.request_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
left join options ro on ro.tenant_id = re.tenant_id and ro.id = re.state_id
where x.application_id = sqlc.arg(application_id)::uuid and coalesce(io.category, '') <> 'cancelled'
 and (re.id::text = sqlc.arg(request)::text or re.id = (select element_ref_id(sqlc.arg(request)::text)))
order by re.number, ie.number;

-- name: GateImpactsInProgress :many
select ie.id::text from scope_impacts x
join elements ie on ie.tenant_id = x.tenant_id and ie.id = x.element_id and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id))
left join options io on io.tenant_id = ie.tenant_id and io.id = ie.state_id
join elements re on re.tenant_id = x.tenant_id and re.id = x.request_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
left join options ro on ro.tenant_id = re.tenant_id and ro.id = re.state_id
where x.application_id = $1 and coalesce(io.category, '') <> 'cancelled'
 and coalesce(io.category, '') <> 'done' and coalesce(ro.category, '') not in ('done', 'cancelled')
order by re.number, ie.number;

-- name: GateWorkPackagesOfRequest :many
select w.element_id::text from ext_work_package w
join elements we on we.tenant_id = w.tenant_id and we.id = w.element_id and we.deleted_at is null and (we.confidential_root_id is null or conf_viewer_ok(we.confidential_root_id))
join spaces ws on ws.tenant_id = we.tenant_id and ws.id = we.space_id
left join options wo on wo.tenant_id = we.tenant_id and wo.id = we.state_id
join elements pe on pe.tenant_id = w.tenant_id and pe.id = w.project_id and pe.deleted_at is null and (pe.confidential_root_id is null or conf_viewer_ok(pe.confidential_root_id))
left join options po on po.tenant_id = pe.tenant_id and po.id = pe.state_id
where w.application_id = sqlc.arg(application_id)::uuid and coalesce(wo.category, '') <> 'cancelled'
  and exists (select 1 from applicability c where c.tenant_id = w.tenant_id and c.target_element_id = w.element_id and c.requirement_element_id is not null)
  and exists (select 1 from project_requests pr join elements re on re.tenant_id = pr.tenant_id and re.id = pr.request_id
	where pr.project_id = w.project_id and (re.id::text = sqlc.arg(request)::text or re.id = (select element_ref_id(sqlc.arg(request)::text))))
order by pe.number, we.number;

-- name: GateWorkPackagesInProgress :many
select w.element_id::text from ext_work_package w
join elements we on we.tenant_id = w.tenant_id and we.id = w.element_id and we.deleted_at is null and (we.confidential_root_id is null or conf_viewer_ok(we.confidential_root_id))
join spaces ws on ws.tenant_id = we.tenant_id and ws.id = we.space_id
left join options wo on wo.tenant_id = we.tenant_id and wo.id = we.state_id
join elements pe on pe.tenant_id = w.tenant_id and pe.id = w.project_id and pe.deleted_at is null and (pe.confidential_root_id is null or conf_viewer_ok(pe.confidential_root_id))
left join options po on po.tenant_id = pe.tenant_id and po.id = pe.state_id
where w.application_id = sqlc.arg(application_id)::uuid and coalesce(wo.category, '') <> 'cancelled'
  and exists (select 1 from applicability c where c.tenant_id = w.tenant_id and c.target_element_id = w.element_id and c.requirement_element_id is not null)
  and coalesce(wo.category, '') not in ('done', 'todo') and coalesce(po.category, '') not in ('done', 'cancelled')
order by pe.number, we.number;

-- name: ResolveApplication :one
select e.id::text from elements e join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
where e.deleted_at is null and (lower(a.code) = lower(sqlc.arg(ref)::text) or e.id = (select element_ref_id(sqlc.arg(ref)::text)) or e.id::text = sqlc.arg(ref)::text) limit 1;

-- name: VerificationInbox :many
with mine as (
	select sh.element_id from role_assignments sh
	join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = sqlc.arg(role_key)::text
	where assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)::uuid)
)
select x.element_id::text as requirement_id, e.ref::text as requirement_key, e.title, x.category, x.scope, ie.ref::text as impact_key, ap.title as application, coalesce(t.name, '')::text as team,
       re.ref::text as request_key, re.title as request_title, im.display_name as implemented_by, coalesce(c.implemented_at, c.updated_at) as since
from applicability c
join mine on mine.element_id = c.requirement_element_id
join ext_requirement x on x.tenant_id = c.tenant_id and x.element_id = c.requirement_element_id and x.stage <> 'not_applicable'
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join elements ie on ie.tenant_id = c.tenant_id and ie.id = c.target_element_id and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id))
join spaces isp on isp.tenant_id = ie.tenant_id and isp.id = ie.space_id
left join options io on io.tenant_id = ie.tenant_id and io.id = ie.state_id
left join ext_impact xi on xi.tenant_id = c.tenant_id and xi.element_id = c.target_element_id
left join ext_work_package xw on xw.tenant_id = c.tenant_id and xw.element_id = c.target_element_id
join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = c.tenant_id and ap.id = coalesce(xi.application_id, xw.application_id)
left join org_units t on t.tenant_id = c.tenant_id and t.id = coalesce(xi.team_id, xw.team_id)
join elements re on (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id)) and re.tenant_id = x.tenant_id and re.id = coalesce(x.request_id, x.project_id)
join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
left join members im on im.tenant_id = c.tenant_id and im.id = c.implemented_by
where c.progress = 'to_verify' and c.status = 'applicable' and coalesce(io.category, '') <> 'cancelled'
  and c.implemented_by is distinct from sqlc.arg(member_id)::uuid
  and not (t.manager_id is not distinct from sqlc.arg(member_id)::uuid)
  and not exists (select 1 from unit_members tm where tm.tenant_id = t.tenant_id and tm.unit_id = t.id and tm.member_id = sqlc.arg(member_id)::uuid)
  and not exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'team_lead'
                  where sh.element_id = c.target_element_id
                    and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)::uuid))
order by coalesce(c.implemented_at, c.updated_at), e.number
limit sqlc.arg(row_limit)::bigint;

-- name: EvidenceCells :many
select x.element_id::text as requirement_id, re.ref::text as requirement_key, c.target_element_id::text as impact_id, ie.ref::text as impact_key, x.verification_check::text as check
from ext_requirement x
join elements re on re.tenant_id = x.tenant_id and re.id = x.element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
join applicability c on c.tenant_id = x.tenant_id and c.requirement_element_id = x.element_id
left join ext_impact xi on xi.tenant_id = c.tenant_id and xi.element_id = c.target_element_id
left join ext_work_package xw on xw.tenant_id = c.tenant_id and xw.element_id = c.target_element_id
join elements ie on ie.tenant_id = c.tenant_id and ie.id = c.target_element_id and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id))
join spaces isp on isp.tenant_id = ie.tenant_id and isp.id = ie.space_id
left join options io on io.tenant_id = ie.tenant_id and io.id = ie.state_id
where x.verification_method = 'evidence' and lower(x.verification_check) = any(sqlc.arg(checks)::text[])
  and coalesce(xi.application_id, xw.application_id) = sqlc.arg(application_id)::uuid
  and (sqlc.arg(request_id)::text = '' or xi.request_id::text = sqlc.arg(request_id)::text
       or exists (select 1 from project_requests pr where pr.project_id = xw.project_id and pr.request_id::text = sqlc.arg(request_id)::text))
  and x.stage not in ('proposed', 'not_applicable')
  and coalesce(c.status, '') <> 'not_applicable' and c.progress in ('open', 'to_verify')
  and coalesce(io.category, '') not in ('done', 'cancelled')
order by re.number, ie.number
for update of c;

-- name: LimitJoinReordering :one
select current_setting('join_collapse_limit')::text as previous, set_config('join_collapse_limit', '1', true)::text as current;

-- name: RestoreJoinReordering :exec
select set_config('join_collapse_limit', sqlc.arg(value)::text, true);
