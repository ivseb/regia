-- name: HandoffsOfFindings :many
select distinct on (h.finding_id) h.finding_id::text as finding_id, h.revision, coalesce(h.owner_id::text, '')::text as owner, coalesce(h.backup_id::text, '')::text as backup,
  h.ticket, h.change_ref, h.next_action,
  coalesce(a.display_name, '')::text as owner_name, coalesce(b.display_name, '')::text as backup_name,
  coalesce(a.status = 'active', false)::bool as owner_active, coalesce(b.status = 'active', false)::bool as backup_active,
  h.decided_at, coalesce(m.display_name, '')::text as decided_by
from cve_handoffs h left join members a on h.tenant_id = a.tenant_id and h.owner_id = a.id
left join members b on h.tenant_id = b.tenant_id and h.backup_id = b.id
left join members m on h.tenant_id = m.tenant_id and h.decided_by = m.id
where h.finding_id = any(sqlc.arg(finding_ids)::uuid[]) order by h.finding_id, h.revision desc;

-- name: OpenFindingAssignee :one
select coalesce(assignee_id::text, '')::text from findings
where id::text = sqlc.arg(id)::text and stage = any(sqlc.arg(open_stages)::text[]) and category = 'vulnerability'
  and not exists (select 1 from elements hx where hx.id in (findings.application_element_id, (select hs.application_element_id from services hs where hs.id = findings.service_id))
  and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id)) for update;

-- name: HandoffState :one
select coalesce((select max(revision) from cve_handoffs where finding_id = sqlc.arg(finding_id)), 0)::int as revision,
  (select count(*) from members where id::text in (sqlc.arg(owner)::text, sqlc.arg(backup)::text) and status = 'active') as active_members;

-- name: InsertHandoff :exec
insert into cve_handoffs (tenant_id, finding_id, revision, owner_id, backup_id, ticket, change_ref, next_action, decided_by, decided_at)
values (app_tenant(), sqlc.arg(finding_id), sqlc.arg(revision), sqlc.arg(owner_id)::uuid, sqlc.arg(backup_id)::uuid, sqlc.arg(ticket), sqlc.arg(change_ref), sqlc.arg(next_action),
  sqlc.narg(decided_by), sqlc.arg(decided_at));
