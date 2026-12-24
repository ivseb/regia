-- name: ExceptionWaiting :many
select coalesce(m.display_name, gb.name, 'ruolo ' || st.approver_role_key, '?')::text
from approval_steps st
left join members m on m.tenant_id = st.tenant_id and m.id = st.approver_member_id
left join governance_bodies gb on gb.tenant_id = st.tenant_id and gb.id = st.approver_body_id
where st.request_id = sqlc.arg(request_id) and st.decision = 'pending'
  and st.ordinal = (select min(ordinal) from approval_steps where request_id = sqlc.arg(request_id) and decision = 'pending');

-- name: ManagesTeam :one
select exists (select 1 from org_units where kind = 'team' and manager_id = sqlc.arg(member_id)::uuid);

-- name: LockFindingsForException :many
select id::text, application_element_id, severity, stage, exception_id is not null as taken, coalesce(validity, '') = 'valid' as valid_secret from findings
where id = any(sqlc.arg(ids)::uuid[])
  and not exists (select 1 from elements hx where hx.id in (findings.application_element_id, (select hs.application_element_id from services hs where hs.id = findings.service_id))
  and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id)) for update;

-- name: NextExceptionNumber :one
select coalesce(max(number), 0) + 1 from vuln_exceptions;

-- name: InsertException :exec
insert into vuln_exceptions (tenant_id, id, number, application_id, reason, compensating, until, risk_score, risk_element_id,
  requested_by, requested_at, kind, waiver_class_id)
values (app_tenant(), sqlc.arg(id), sqlc.arg(number), sqlc.arg(application_id), sqlc.arg(reason), sqlc.arg(compensating), sqlc.arg(until),
  sqlc.arg(risk_score), sqlc.narg(risk_element_id), sqlc.narg(requested_by), sqlc.arg(requested_at), sqlc.arg(kind), sqlc.narg(waiver_class_id));

-- name: InsertExceptionFindings :exec
insert into vuln_exception_findings (tenant_id, exception_id, finding_id) select app_tenant(), sqlc.arg(exception_id), unnest(sqlc.arg(finding_ids)::uuid[]);

-- name: TakeFindingsForException :exec
update findings set exception_id = sqlc.arg(exception_id)::uuid where id = any(sqlc.arg(finding_ids)::uuid[]);

-- name: SetExceptionApproval :exec
update vuln_exceptions set approval_request_id = sqlc.arg(approval_request_id)::uuid where id = sqlc.arg(id);

-- name: InsertExceptionRequestedEvents :exec
insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, from_stage, to_stage, note)
select app_tenant(), f.id, sqlc.arg(at), sqlc.narg(actor_id)::uuid, 'exception_requested', f.stage, f.stage, sqlc.arg(note)::text from findings f where f.id = any(sqlc.arg(finding_ids)::uuid[]);

-- name: LinkRiskToApplication :exec
insert into relations (tenant_id, id, type_id, source_id, target_id, created_by)
select app_tenant(), gen_random_uuid(), rt.id, sqlc.arg(risk_id), sqlc.arg(application_id), sqlc.narg(created_by)::uuid from relation_types rt where rt.key = 'risk_of'
on conflict do nothing;

-- name: ExceptionForRisk :one
select application_id::text, status from vuln_exceptions where id::text = sqlc.arg(id)::text
  and not exists (select 1 from elements hx where hx.id = vuln_exceptions.application_id and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id)) for update;

-- name: SetExceptionRiskElement :exec
update vuln_exceptions set risk_element_id = sqlc.narg(risk_element_id) where id = sqlc.arg(id);

-- name: ExceptionRequester :one
select status, requested_by from vuln_exceptions where id::text = sqlc.arg(id)::text
  and not exists (select 1 from elements hx where hx.id = vuln_exceptions.application_id and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id)) for update;
