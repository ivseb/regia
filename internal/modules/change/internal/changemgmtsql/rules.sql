-- name: ApprovalForStage :one
select rq.id::text as request_id, st.meeting_id, b.kind as body_kind
from approval_requests rq
join approval_steps st on st.tenant_id = rq.tenant_id and st.request_id = rq.id
left join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id
where rq.element_id = sqlc.arg(element_id) and rq.stage = sqlc.arg(stage) and rq.status in ('approved', 'approved_with_conditions')
  and st.decision in ('approved', 'approved_with_conditions')
order by rq.requested_at desc, st.decided_at desc nulls last limit 1;

-- name: SetReporter :exec
update elements set reporter_id = $2 where id = $1 and reporter_id is null;

-- name: HasRoleHolder :one
select exists (select 1 from role_assignments sh
    join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = sqlc.arg(role_key)
    where sh.element_id = sqlc.arg(element_id));

-- name: RemoveConcerns :execrows
delete from relations r using relation_types rt
where rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(relation_key)
  and r.source_id = sqlc.arg(source_id) and r.target_id::text = any(sqlc.arg(targets)::text[]);

-- name: PlanWho :many
select distinct coalesce(m.display_name, g.name)::text as who from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = any(sqlc.arg(role_keys)::text[])
left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
where sh.element_id = sqlc.arg(element_id) and coalesce(m.display_name, g.name) is not null order by 1 limit 6;

-- name: ConcernedApplicationFacts :many
select r.target_id::text as id, coalesce(a.criticality, '')::text as criticality from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(relation_key)
join elements e on e.tenant_id = r.tenant_id and e.id = r.target_id and e.deleted_at is null
left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
where r.source_id::text = sqlc.arg(source_id)::text order by 1;

-- name: ExposurePolicy :one
select exposure_field, exposure_values from vuln_policy;

-- name: BlockingCounts :one
select
    (select count(*) from findings where application_element_id::text = any(sqlc.arg(app_ids)::text[]) and status = 'open' and severity in ('critical', 'high'))::bigint as cves,
    (select count(*) from findings where application_element_id::text = any(sqlc.arg(app_ids)::text[]) and stage in ('open', 'taken', 'in_progress') and validity = 'valid')::bigint as valid_secrets,
    (select count(*) from vuln_exceptions where application_id::text = any(sqlc.arg(app_ids)::text[]) and status in ('pending', 'approved'))::bigint as waivers;

-- name: PipelineChecks :one
select count(*)::bigint as total, (count(*) filter (where verdict = 'passed'))::bigint as green from (
    select distinct on (sv.id) c.verdict from services sv join check_runs c on c.tenant_id = sv.tenant_id and c.service_id = sv.id
    where sv.application_element_id::text = any(sqlc.arg(app_ids)::text[]) order by sv.id, c.at desc) x;
