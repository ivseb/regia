-- name: PackRequestRows :many
select c.number::text as number, q.title, coalesce(q.due_date::text, '')::text as due, q.status, coalesce(m.display_name, '')::text as assignee,
  q.response, coalesce(q.response_url, '')::text as response_url, sp.key as space_key
from grc_audit_requests q join elements c on c.tenant_id = q.tenant_id and c.id = q.control_element_id
join spaces sp on sp.tenant_id = c.tenant_id and sp.id = c.space_id
left join members m on m.tenant_id = q.tenant_id and m.id = q.assignee_id where q.engagement_id = sqlc.arg(engagement_id) order by q.requested_at;

-- name: PackFindingRows :many
select c.ref, f.severity, f.title, f.status, f.action_plan, coalesce(f.action_due::text, '')::text as action_due, f.closure_note
from grc_audit_findings f join elements c on c.tenant_id = f.tenant_id and c.id = f.control_element_id
join spaces sp on sp.tenant_id = c.tenant_id and sp.id = c.space_id where f.engagement_id = sqlc.arg(engagement_id) order by f.opened_at;

-- name: OpenEngagementIDs :many
select id::text from grc_audit_engagements where status = 'open' order by created_at desc;

-- name: UpdateEngagementFields :exec
update grc_audit_engagements set title = sqlc.arg(title), note = sqlc.arg(note), period_from = sqlc.arg(period_from), period_to = sqlc.arg(period_to)
where id = sqlc.arg(id);

-- name: DeleteScopeOutside :exec
delete from grc_audit_scope where engagement_id = sqlc.arg(engagement_id) and kind = sqlc.arg(kind) and not (element_id::text = any(sqlc.arg(keep)::text[]));

-- name: InsertScopeList :exec
insert into grc_audit_scope (tenant_id, engagement_id, element_id, kind)
select app_tenant(), sqlc.arg(engagement_id), c, sqlc.arg(kind) from unnest(sqlc.arg(element_ids)::uuid[]) c on conflict do nothing;

-- name: CountControlsWithWork :one
select count(*) from unnest(sqlc.arg(control_ids)::uuid[]) c where
  exists (select 1 from grc_audit_reviews where engagement_id = sqlc.arg(engagement_id) and control_element_id = c)
  or exists (select 1 from grc_audit_samples where engagement_id = sqlc.arg(engagement_id) and control_element_id = c)
  or exists (select 1 from grc_audit_requests where engagement_id = sqlc.arg(engagement_id) and control_element_id = c)
  or exists (select 1 from grc_audit_findings where engagement_id = sqlc.arg(engagement_id) and control_element_id = c);

-- name: PackAttachments :many
select e.ref, a.name, encode(a.sha256, 'hex')::text as sha, a.size_bytes
from attachments a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where a.element_id = any(sqlc.arg(element_ids)::uuid[]) and a.removed_at is null order by e.number, a.created_at;
