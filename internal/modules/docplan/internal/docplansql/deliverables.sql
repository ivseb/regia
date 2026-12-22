-- name: DocCounts :one
-- Documenti richiesti e non approvati del progetto.
select (count(*) filter (where d.status <> 'cancelled'))::int as required, (count(*) filter (where d.status not in ('cancelled', 'accepted')))::int as missing
from ext_deliverable d join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null
where d.internal and d.project_id = sqlc.arg(project_id);

-- name: MissingDocs :many
-- Documenti richiesti non approvati; con phase_id solo quelli che servono entro quella fase (la sua e le precedenti).
select e.title, coalesce(pe.ref, '')::text as page_key, coalesce(am.display_name, ag.name, '')::text as author, coalesce(d.author_member_id::text, '')::text as author_id,
  coalesce(ph.name, '')::text as phase, coalesce(ap.names, '')::text as approvers
from ext_deliverable d
join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null
left join elements pe on pe.tenant_id = d.tenant_id and pe.id = d.kb_page_id
left join members am on am.tenant_id = d.tenant_id and am.id = d.author_member_id
left join groups ag on ag.tenant_id = d.tenant_id and ag.id = d.author_group_id
left join plan_phases ph on ph.tenant_id = d.tenant_id and ph.id = d.plan_phase_id
left join lateral (select string_agg(coalesce(m.display_name, g.name), ', ' order by coalesce(m.display_name, g.name)) names
  from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'doc_approver'
  left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
  left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
  where sh.element_id = d.kb_page_id) ap on true
where d.internal and d.project_id = sqlc.arg(project_id) and d.status not in ('cancelled', 'accepted')
  and (sqlc.arg(phase_id)::text = '' or (ph.id is not null and ph.ordinal <= (select ordinal from plan_phases where id::text = sqlc.arg(phase_id)::text)))
order by ph.ordinal nulls last, e.number;

-- name: ProjectDocs :many
-- I documenti richiesti a un progetto, come li vede la scheda.
select e.id, coalesce(e.ref, '')::text as ref, e.title, d.plan_row_key::text as row_key, d.status, coalesce(o.name, '')::text as state, d.no_longer_required,
  coalesce(ph.name, '')::text as phase, coalesce(ph.id::text, '')::text as phase_id, coalesce(pe.ref, '')::text as page_key, coalesce(pe.title, '')::text as page_title,
  coalesce(po.name, '')::text as page_state, coalesce(k.version, 0)::int as page_version,
  k.approved_version, coalesce(am.display_name, ag.name, '')::text as author, coalesce(k.controlled, false)::bool as has_approver,
  coalesce(r.source, '')::text as source, d.decision_note,
  d.author_member_id, d.author_group_id,
  coalesce((select array_agg(coalesce(m.display_name, g.name) order by coalesce(m.display_name, g.name))
    from role_assignments sh join roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id and sr.key = 'doc_approver'
    left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
    left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
    where sh.element_id = d.kb_page_id), '{}')::text[] as approvers
from ext_deliverable d
join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join plan_phases ph on ph.tenant_id = d.tenant_id and ph.id = d.plan_phase_id
left join elements pe on pe.tenant_id = d.tenant_id and pe.id = d.kb_page_id and pe.deleted_at is null
left join options po on po.tenant_id = pe.tenant_id and po.id = pe.state_id
left join kb_pages k on k.tenant_id = d.tenant_id and k.element_id = d.kb_page_id
left join members am on am.tenant_id = d.tenant_id and am.id = d.author_member_id
left join groups ag on ag.tenant_id = d.tenant_id and ag.id = d.author_group_id
left join document_plan_rows r on r.tenant_id = d.tenant_id and r.key = d.plan_row_key
where d.internal and d.project_id = sqlc.arg(project_id)
order by ph.ordinal nulls last, e.number;

-- name: MemberInGroup :one
select (sqlc.arg(group_id)::uuid in (select member_groups(sqlc.arg(member_id)::uuid)))::bool as member;

-- name: RecentlyReminded :one
select coalesce(reminded_at > now() - make_interval(secs => sqlc.arg(secs)::int), false)::bool as reminded from ext_deliverable where element_id = sqlc.arg(element_id);

-- name: MarkReminded :exec
update ext_deliverable set reminded_at = now() where element_id = sqlc.arg(element_id);

-- name: ProjectPhases :many
select id, name, gate_enabled from plan_phases where project_id = sqlc.arg(project_id) order by ordinal;

-- name: DeliverableForAuthor :one
select d.project_id, d.status, d.kb_page_id from ext_deliverable d where d.element_id = sqlc.arg(element_id) and d.internal;

-- name: DeliverableForRemind :one
select d.project_id, d.status, d.kb_page_id, d.author_member_id, d.author_group_id
from ext_deliverable d where d.element_id = sqlc.arg(element_id) and d.internal;

-- name: DeliverableForComplete :one
select d.project_id, d.status, d.kb_page_id, d.author_member_id, d.author_group_id, coalesce(k.controlled, false)::bool as controlled, coalesce(k.version, 0)::int as version
from ext_deliverable d left join kb_pages k on k.tenant_id = d.tenant_id and k.element_id = d.kb_page_id
where d.element_id = sqlc.arg(element_id) and d.internal;

-- name: ActiveMember :one
select display_name, status from members where id = sqlc.arg(id);

-- name: GroupName :one
select name from groups where id = sqlc.arg(id);

-- name: SetAuthor :exec
update ext_deliverable set author_member_id = nullif(sqlc.arg(member_id)::text, '')::uuid, author_group_id = nullif(sqlc.arg(group_id)::text, '')::uuid
where element_id = sqlc.arg(element_id);

-- name: SetPageAssignee :exec
update elements set assignee_id = nullif(sqlc.arg(member_id)::text, '')::uuid where id = sqlc.arg(id);

-- name: SetCompletedVersion :exec
update ext_deliverable set completed_version = sqlc.arg(version) where element_id = sqlc.arg(element_id);

-- name: FirstProjectRequest :one
select request_id from project_requests where project_id = sqlc.arg(project_id) order by created_at, request_id limit 1;
