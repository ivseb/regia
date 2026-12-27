-- name: PolicyDueDays :one
select coalesce((rules->>'due_days')::int, 0)::int as days from approval_policies where id = $1;

-- name: SetRequestDue :exec
update approval_requests set due_at = $2 where id = $1;

-- name: RequestAdminScope :one
select coalesce(rq.policy_id::text, '')::text as policy_id, coalesce(p.stage, '')::text as stage, coalesce(et.key, '')::text as type_key
from approval_requests rq
left join approval_policies p on p.tenant_id = rq.tenant_id and p.id = rq.policy_id
left join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id
left join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id
where rq.id = $1;

-- name: ActiveAssignees :one
select
	coalesce(array_agg(distinct a.member_id::text) filter (where a.member_id is not null), '{}')::text[] as members,
	coalesce(array_agg(distinct a.group_id::text) filter (where a.group_id is not null), '{}')::text[] as groups,
	coalesce(array_agg(distinct a.body_id::text) filter (where a.body_id is not null), '{}')::text[] as bodies
from approval_step_assignees a
join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id
where st.request_id = sqlc.arg(request_id)::uuid and st.decision = 'pending'
  and st.ordinal = (select min(ordinal) from approval_steps where request_id = sqlc.arg(request_id)::uuid and decision = 'pending');

-- name: ActingSubstitutes :many
select distinct d.to_member_id::text from delegations d
where d.from_member_id = any(sqlc.arg(members)::uuid[]) and d.scope in ('approvals', 'all') and now() between d.valid_from and d.valid_to;

-- name: LastReminder :one
select reminded_at from approval_requests where id = $1;

-- name: MarkReminded :exec
update approval_requests set reminded_at = now() where id = $1;

-- name: TenantsWithOverdue :many
select distinct tenant_id::text from approval_requests
where status = 'pending' and due_at is not null and due_at < now() and escalated_at is null;

-- name: OverdueForEscalation :many
select id::text as id, coalesce(element_id::text, '')::text as element_id, stage, coalesce(requested_by::text, '')::text as requested_by,
	coalesce(policy_id::text, '')::text as policy_id, due_at
from approval_requests where status = 'pending' and due_at is not null and due_at < now() and escalated_at is null
for update skip locked;

-- name: MarkEscalated :exec
update approval_requests set escalated_at = now() where id = $1;

-- name: PendingDeciderNames :one
select coalesce(string_agg(distinct coalesce(m.display_name, g.name, b.name), ', '), '')::text
from approval_step_assignees a
join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id
left join members m on m.tenant_id = a.tenant_id and m.id = a.member_id
left join groups g on g.tenant_id = a.tenant_id and g.id = a.group_id
left join governance_bodies b on b.tenant_id = a.tenant_id and b.id = a.body_id
where st.request_id = $1 and st.decision = 'pending';

-- name: PolicyOwners :one
with o as (
	select * from config_assignments
	where area = sqlc.arg(area)::text and ((kind = '' and key = '') or (kind = sqlc.arg(kind)::text and key = sqlc.arg(key)::text)))
select
	coalesce((select array_agg(distinct m.id::text) from members m where m.status = 'active'
	  and exists (select from o where o.group_id is null and assignment_held(o.member_id, null, o.holder_unit_id, m.id))), '{}')::text[] as members,
	coalesce((select array_agg(distinct o.group_id::text) from o where o.group_id is not null), '{}')::text[] as groups;

-- name: DeciderNames :many
select n::text from (
	select display_name n, 0 k from members where id::text = any(sqlc.arg(members)::text[])
	union all select name, 1 from groups where id::text = any(sqlc.arg(groups)::text[])
	union all select name, 2 from governance_bodies where id::text = any(sqlc.arg(bodies)::text[])
) x order by k, n;

-- name: ActorAmongDeciders :one
select
	exists (select 1 from member_groups(sqlc.arg(member_id)::uuid) g where g::text = any(sqlc.arg(groups)::text[]))
	or exists (select 1 from governance_body_members bm where bm.voting and bm.member_id = sqlc.arg(member_id)::uuid and bm.body_id::text = any(sqlc.arg(bodies)::text[]))
	or exists (select 1 from governance_body_groups bg where bg.voting and bg.group_id in (select member_groups(sqlc.arg(member_id)::uuid)) and bg.body_id::text = any(sqlc.arg(bodies)::text[]))
	as among;

-- name: MayDecideOwnRequest :one
select ((select count(*) from members where status = 'active') <= 1
  or not exists (select from approval_requesters_barred(sqlc.arg(request_id)::uuid) b where b.member_id = sqlc.arg(member_id)::uuid))::boolean;

-- name: ProjectManagerOfDocumented :one
select exists (
	select 1 from relations r
	join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'documents'
	join role_assignments sh on sh.tenant_id = r.tenant_id and sh.element_id = r.target_id
		and assignment_active(sh.valid_from, sh.expires_at)
	join roles ro on ro.tenant_id = sh.tenant_id and ro.id = sh.role_id and ro.key in ('project_manager', 'pmo')
	where r.source_id = sqlc.arg(element_id)
	  and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)::uuid));

-- name: WaitingRequests :many
select q.id::text as request_id, coalesce(e.id::text, '')::text as element_id, coalesce(e.ref, '')::text as element_key, coalesce(e.title, q.title)::text as title,
	q.stage, q.subject, q.requested_at, q.due_at, q.reminded_at
from approval_requests q
left join elements e on e.tenant_id = q.tenant_id and e.id = q.element_id and e.deleted_at is null
	and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
where q.status = 'pending' and q.requested_by = sqlc.arg(member_id)::uuid and (e.id is not null or (q.element_id is null and q.title <> ''))
order by q.requested_at limit 100;

-- name: StalledProjectRequests :many
select q.id::text as request_id, e.id::text as element_id, e.ref as element_key, e.title, q.stage, q.subject, q.requested_at, q.due_at, q.reminded_at, p.ref as project_key, p.title as project_title
from approval_requests q
join elements e on e.tenant_id = q.tenant_id and e.id = q.element_id and e.deleted_at is null
	and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join ext_work_package w on w.tenant_id = e.tenant_id and w.element_id = e.id
join elements p on p.tenant_id = e.tenant_id and p.id = coalesce(w.project_id, e.id) and p.deleted_at is null and p.resolved_at is null
join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id and t.key = 'project'
where q.status = 'pending' and q.requested_by is distinct from sqlc.arg(member_id)::uuid
  and exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'project_manager'
	where sh.element_id = p.id and assignment_active(sh.valid_from, sh.expires_at)
	  and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)::uuid))
order by q.requested_at limit 50;
