-- Il lavoro aperto assegnato alla persona, di qualunque tipo: attività, story, difetti, rischi, voci di piano.
-- name: WorkItems :many
select e.id::text as id, coalesce(e.ref, '')::text as key, e.title, et.name as detail from elements e
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.assignee_id = sqlc.arg(member_id)::uuid and e.deleted_at is null and not e.is_draft and coalesce(o.category, '') not in ('done', 'cancelled')
order by et.name, sp.key, e.number;

-- Condizioni di approvazione ancora da soddisfare.
-- name: ConditionItems :many
select c.id::text as id, coalesce(e.ref, '')::text as key, c.text as title, ''::text as detail from approval_conditions c
join approval_requests rq on rq.tenant_id = c.tenant_id and rq.id = c.request_id
left join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id
where c.owner_id = sqlc.arg(member_id)::uuid and c.status = 'open' and e.deleted_at is null order by c.due_date nulls last, c.created_at;

-- Vulnerabilità e altri problemi di sicurezza presi in carico e non ancora chiusi.
-- name: FindingItems :many
select f.id::text as id, coalesce(f.cve, f.rule_ref, '')::text as key, coalesce(nullif(f.summary, ''), f.package, '')::text as title, coalesce(a.title, '')::text as detail
from findings f left join elements a on a.tenant_id = f.tenant_id and a.id = f.application_element_id
where f.assignee_id = sqlc.arg(member_id)::uuid and f.stage in ('open', 'taken', 'in_progress') order by f.due_at nulls last, f.id;

-- name: TestItems :many
select i.id::text as id, i.test_key as key, i.test_name as title, s.name as detail from test_set_items i
join test_sets s on s.tenant_id = i.tenant_id and s.id = i.test_set_id
where i.assignee_id = sqlc.arg(member_id)::uuid and s.origin = 'native' and s.status = 'open' and i.status in ('no_run', 'not_completed', 'blocked')
order by s.name, i.position, i.id;

-- name: AuditRequestItems :many
select q.id::text as id, coalesce(e.ref, '')::text as key, q.title, ''::text as detail from grc_audit_requests q
join elements e on e.tenant_id = q.tenant_id and e.id = q.control_element_id
where q.assignee_id = sqlc.arg(member_id)::uuid and q.status = 'open' order by q.due_date nulls last, q.requested_at;
