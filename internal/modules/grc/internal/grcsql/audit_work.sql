-- name: ControlInfo :one
select e.ref, e.title, coalesce(x.owner_id::text, '')::text as owner from ext_control x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where x.element_id = sqlc.arg(element_id);

-- name: ListRequests :many
select q.id::text as id, q.engagement_id::text as engagement_id, c.id::text as control_id, c.ref as control_key, c.title as control_title,
  ev.id as evidence_id, coalesce(ev.ref, '')::text as evidence_key, coalesce(ev.title, '')::text as evidence_title,
  q.title, q.body, q.due_date, coalesce(q.assignee_id::text, '')::text as assignee_id, coalesce(am.display_name, '')::text as assignee,
  q.status, q.response, coalesce(q.response_url, '')::text as response_url,
  rv.id as response_evidence_id, coalesce(rv.ref, '')::text as response_evidence_key, coalesce(rv.title, '')::text as response_evidence_title,
  coalesce(rm.display_name, '')::text as requested_by, q.requested_at, coalesce(nm.display_name, '')::text as answered_by, q.answered_at, q.closed_at,
  coalesce(x.owner_id::text, '')::text as owner
from grc_audit_requests q
join elements c on c.tenant_id = q.tenant_id and c.id = q.control_element_id
join spaces sp on sp.tenant_id = c.tenant_id and sp.id = c.space_id
join ext_control x on x.tenant_id = c.tenant_id and x.element_id = c.id
left join elements ev on ev.tenant_id = q.tenant_id and ev.id = q.evidence_element_id
left join spaces esp on esp.tenant_id = ev.tenant_id and esp.id = ev.space_id
left join elements rv on rv.tenant_id = q.tenant_id and rv.id = q.response_evidence_id
left join spaces rsp on rsp.tenant_id = rv.tenant_id and rsp.id = rv.space_id
left join members am on am.tenant_id = q.tenant_id and am.id = q.assignee_id
left join members rm on rm.tenant_id = q.tenant_id and rm.id = q.requested_by
left join members nm on nm.tenant_id = q.tenant_id and nm.id = q.answered_by
where (sqlc.narg(id)::uuid is null or q.id = sqlc.narg(id)::uuid)
  and (sqlc.narg(engagement_id)::uuid is null or q.engagement_id = sqlc.narg(engagement_id)::uuid)
  and (sqlc.narg(control_id)::uuid is null or q.control_element_id = sqlc.narg(control_id)::uuid)
  and (sqlc.narg(assignee_id)::uuid is null or q.assignee_id = sqlc.narg(assignee_id)::uuid)
  and (sqlc.narg(other_than_assignee)::uuid is null or q.assignee_id is distinct from sqlc.narg(other_than_assignee)::uuid)
  and (not sqlc.arg(only_open)::boolean or q.status = 'open')
order by (q.status = 'open') desc, q.due_date nulls last, q.requested_at desc;

-- name: InsertRequest :one
insert into grc_audit_requests (tenant_id, engagement_id, control_element_id, evidence_element_id, title, body, due_date, assignee_id, requested_by)
values (app_tenant(), sqlc.arg(engagement_id), sqlc.arg(control_id), sqlc.narg(evidence_id), sqlc.arg(title), sqlc.arg(body), sqlc.narg(due_date),
  sqlc.arg(assignee_id), sqlc.narg(requested_by))
returning id::text;

-- name: AnswerRequest :exec
update grc_audit_requests set status = 'answered', response = sqlc.arg(response), response_url = sqlc.narg(response_url),
  response_evidence_id = sqlc.narg(response_evidence_id), answered_by = sqlc.narg(answered_by), answered_at = now()
where id = sqlc.arg(id);

-- name: RequestRequester :one
select coalesce(requested_by::text, '')::text from grc_audit_requests where id = sqlc.arg(id);

-- name: CloseRequestRow :exec
update grc_audit_requests set status = 'closed', closed_at = now() where id = sqlc.arg(id);

-- name: UpdateRequestFields :exec
update grc_audit_requests set title = sqlc.arg(title), body = sqlc.arg(body), due_date = sqlc.narg(due_date) where id = sqlc.arg(id);

-- name: ListAuditComments :many
select k.id::text as id, ev.id as evidence_id, coalesce(ev.ref, '')::text as evidence_key, coalesce(ev.title, '')::text as evidence_title, k.body,
  coalesce(m.display_name, '')::text as author, coalesce(k.author_id::text, '')::text as author_id, k.created_at
from grc_audit_comments k left join elements ev on ev.tenant_id = k.tenant_id and ev.id = k.evidence_element_id
left join spaces esp on esp.tenant_id = ev.tenant_id and esp.id = ev.space_id
left join members m on m.tenant_id = k.tenant_id and m.id = k.author_id
where k.control_element_id = sqlc.arg(control_id) order by k.created_at;

-- name: InsertAuditComment :one
insert into grc_audit_comments (tenant_id, control_element_id, evidence_element_id, engagement_id, body, author_id)
values (app_tenant(), sqlc.arg(control_id), sqlc.narg(evidence_id), sqlc.narg(engagement_id), sqlc.arg(body), sqlc.narg(author_id))
returning id::text;

-- name: AuditCommentRecipients :many
select distinct x from (
  select author_id::text x from grc_audit_comments where control_element_id = sqlc.arg(control_id)
  union select requested_by::text from grc_audit_requests where control_element_id = sqlc.arg(control_id)
  union select opened_by::text from grc_audit_findings where control_element_id = sqlc.arg(control_id)) u where x is not null;

-- name: ListFindings :many
select f.id::text as id, f.engagement_id::text as engagement_id, c.id::text as control_id, c.ref as control_key, c.title as control_title,
  f.severity, f.title, f.description, f.status, f.action_plan, f.action_due, coalesce(pm.display_name, '')::text as plan_by, f.plan_at,
  f.closure_note, coalesce(om.display_name, '')::text as opened_by, f.opened_at, coalesce(cm.display_name, '')::text as closed_by, f.closed_at,
  coalesce(x.owner_id::text, '')::text as owner
from grc_audit_findings f join elements c on c.tenant_id = f.tenant_id and c.id = f.control_element_id
join spaces sp on sp.tenant_id = c.tenant_id and sp.id = c.space_id
join ext_control x on x.tenant_id = c.tenant_id and x.element_id = c.id
left join members pm on pm.tenant_id = f.tenant_id and pm.id = f.plan_by
left join members om on om.tenant_id = f.tenant_id and om.id = f.opened_by
left join members cm on cm.tenant_id = f.tenant_id and cm.id = f.closed_by
where (sqlc.narg(id)::uuid is null or f.id = sqlc.narg(id)::uuid)
  and (sqlc.narg(engagement_id)::uuid is null or f.engagement_id = sqlc.narg(engagement_id)::uuid)
  and (sqlc.narg(control_id)::uuid is null or f.control_element_id = sqlc.narg(control_id)::uuid)
order by (f.status = 'closed'), array_position(array['critical','high','medium','low'], f.severity), f.opened_at desc;

-- name: InsertFinding :one
insert into grc_audit_findings (tenant_id, engagement_id, control_element_id, severity, title, description, opened_by)
values (app_tenant(), sqlc.arg(engagement_id), sqlc.arg(control_id), sqlc.arg(severity), sqlc.arg(title), sqlc.arg(description), sqlc.narg(opened_by))
returning id::text;

-- name: ProposeFindingPlan :exec
update grc_audit_findings set status = 'plan_proposed', action_plan = sqlc.arg(action_plan), action_due = sqlc.narg(action_due),
  plan_by = sqlc.narg(plan_by), plan_at = now()
where id = sqlc.arg(id);

-- name: FindingOpener :one
select coalesce(opened_by::text, '')::text from grc_audit_findings where id = sqlc.arg(id);

-- name: CloseFindingRow :exec
update grc_audit_findings set status = 'closed', closure_note = sqlc.arg(closure_note), closed_by = sqlc.narg(closed_by), closed_at = now()
where id = sqlc.arg(id);

-- name: FindingPlanner :one
select coalesce(plan_by::text, '')::text from grc_audit_findings where id = sqlc.arg(id);

-- name: UpdateFindingFields :exec
update grc_audit_findings set title = sqlc.arg(title), description = sqlc.arg(description), severity = sqlc.arg(severity) where id = sqlc.arg(id);
