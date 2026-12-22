-- name: ApplicationCriticality :one
select criticality from ext_application where element_id = sqlc.arg(application_id);

-- name: InsertRemediationStep :exec
insert into vuln_remediation_steps (tenant_id, id, exception_id, ordinal, action, due, owner_id)
values (app_tenant(), sqlc.arg(id), sqlc.arg(exception_id), sqlc.arg(ordinal), sqlc.arg(action), sqlc.arg(due), sqlc.narg(owner_id));

-- name: RemediationSteps :many
select st.id::text as id, st.ordinal, st.action, st.due, st.owner_id, om.display_name as owner, st.done, dm.display_name as done_by,
  st.done_at, st.note from vuln_remediation_steps st
left join members om on om.tenant_id = st.tenant_id and om.id = st.owner_id
left join members dm on dm.tenant_id = st.tenant_id and dm.id = st.done_by
where st.exception_id = sqlc.arg(exception_id) order by st.ordinal;

-- name: RemediationStepOwnership :one
select x.id::text as exception_id, x.application_id::text as application_id, st.owner_id, x.requested_by, x.status
from vuln_remediation_steps st join vuln_exceptions x on x.tenant_id = st.tenant_id and x.id = st.exception_id
where st.id::text = sqlc.arg(id) for update of st;

-- name: MarkRemediationStepDone :exec
update vuln_remediation_steps set done = true, done_by = sqlc.narg(done_by), done_at = sqlc.arg(done_at), note = sqlc.arg(note) where id::text = sqlc.arg(id);

-- name: ReopenRemediationStep :exec
update vuln_remediation_steps set done = false, done_by = null, done_at = null, note = sqlc.arg(note), late_notice_at = null where id::text = sqlc.arg(id);

-- name: LateRemediationSteps :many
select st.id::text as id, st.ordinal, st.due, x.number, x.application_id::text as application_id, st.owner_id, x.requested_by
from vuln_remediation_steps st join vuln_exceptions x on x.tenant_id = st.tenant_id and x.id = st.exception_id
where not st.done and st.due < sqlc.arg(today)::date and st.late_notice_at is null and x.status = 'approved'
order by st.due for update of st skip locked;

-- name: MarkRemediationStepLate :exec
update vuln_remediation_steps set late_notice_at = sqlc.arg(late_notice_at) where id::text = sqlc.arg(id);

-- name: ExceptionToRenew :one
select application_id::text as application_id, status, kind, compensating, until, renewal_count, waiver_class_id, risk_element_id
from vuln_exceptions where id::text = sqlc.arg(id) for update;

-- name: ExceptionWorstSeverity :one
select coalesce((array_agg(f.severity order by case f.severity when 'critical' then 4 when 'high' then 3 when 'medium' then 2 else 1 end desc))[1], '')::text
from vuln_exception_findings l join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id where l.exception_id::text = sqlc.arg(id);

-- name: RenewalPending :one
select exists (select 1 from vuln_exceptions where renewal_of::text = sqlc.arg(id)::text and status = 'pending');

-- name: RenewableFindings :many
select f.id::text as id, f.severity from vuln_exception_findings l join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id
where l.exception_id::text = sqlc.arg(id) and f.stage in ('open','taken','in_progress','exception');

-- name: UnfinishedRemediationSteps :many
select action, due, coalesce(owner_id::text, '')::text as owner from vuln_remediation_steps where exception_id::text = sqlc.arg(id) and not done order by ordinal;

-- name: InsertRenewalException :exec
insert into vuln_exceptions (tenant_id, id, number, application_id, reason, compensating, until, risk_score, risk_element_id,
  requested_by, requested_at, kind, waiver_class_id, renewal_of, renewal_count)
values (app_tenant(), sqlc.arg(id), sqlc.arg(number), sqlc.arg(application_id), sqlc.arg(reason), sqlc.arg(compensating), sqlc.arg(until), sqlc.arg(risk_score),
  sqlc.narg(risk_element_id), sqlc.narg(requested_by), sqlc.arg(requested_at), sqlc.arg(kind), sqlc.narg(waiver_class_id), sqlc.arg(renewal_of)::uuid, sqlc.arg(renewal_count));
