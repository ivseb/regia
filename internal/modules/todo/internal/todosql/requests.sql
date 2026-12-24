-- name: EmptyGroups :many
select g.id::text from groups g where g.system_kind is null and not exists (select 1 from group_members gm
	join members m on m.tenant_id = gm.tenant_id and m.id = gm.member_id and m.status in ('active', 'invited')
	where gm.tenant_id = g.tenant_id and gm.group_id = g.id and (gm.expires_at is null or gm.expires_at > now()));

-- name: CancelledProjectCandidates :many
select e.id::text as id, p.id::text as project_id, coalesce(p.ref, '')::text as project_key, p.title as project_title,
	exists (select 1 from role_assignments ra where ra.element_id = e.id and ra.group_id = any(sqlc.arg(empty_groups)::uuid[]))::boolean as unattended
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
-- Con più progetti la richiesta compare una volta sola, e solo se nessuno è ancora in lavorazione.
join lateral (select c.id, c.ref, c.title from project_requests pr
     join elements c on c.tenant_id = pr.tenant_id and c.id = pr.project_id and c.deleted_at is null
          and (c.confidential_root_id is null or conf_viewer_ok(c.confidential_root_id))
     join options co on co.tenant_id = c.tenant_id and co.id = c.state_id and co.category = 'cancelled'
     where pr.tenant_id = e.tenant_id and pr.request_id = e.id
     order by pr.carries_request_scope desc, pr.created_at, c.id limit 1) p on true
where e.deleted_at is null and e.resolved_at is null and not e.is_draft
	and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	and not exists (select 1 from project_requests pr
		join elements a on a.tenant_id = pr.tenant_id and a.id = pr.project_id and a.deleted_at is null
		left join options ao on ao.tenant_id = a.tenant_id and ao.id = a.state_id
		where pr.tenant_id = e.tenant_id and pr.request_id = e.id and coalesce(ao.category, '') not in ('done', 'cancelled'))
	and e.id in (
		select element_id from role_assignments where element_id is not null and (assignment_held(member_id, group_id, holder_unit_id, sqlc.arg(member_id)) or group_id = any(sqlc.arg(empty_groups)::uuid[]))
	)
order by e.updated_at limit 50;

-- name: ClosureAsks :many
select c.id::text as id, e.id::text as element_id, coalesce(e.ref, '')::text as key, e.title, coalesce(o.name, '')::text as state,
	coalesce(m.display_name, '')::text as requested_by, c.reason, c.created_at
from request_closures c
join elements e on e.tenant_id = c.tenant_id and e.id = c.element_id and e.deleted_at is null and e.resolved_at is null
     and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join members m on m.tenant_id = c.tenant_id and m.id = c.requested_by
where c.answered_at is null
  and (exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'demand_manager'
               where sh.element_id = e.id and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)))
       or (sqlc.arg(as_admin)::boolean and not exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'demand_manager'
               where sh.element_id = e.id)))
order by c.created_at limit 100;

-- name: UpdateAsks :many
select distinct on (e.id) e.id::text as id, e.ref, e.title, coalesce(a.display_name, '')::text as requested_by,
       coalesce(n.payload->>'quote', '')::text as quote, n.created_at
from notifications n
join elements e on e.tenant_id = n.tenant_id and e.id = n.element_id and e.deleted_at is null and e.resolved_at is null
     and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join members a on a.tenant_id = n.tenant_id and a.id = n.actor_id
where n.member_id = sqlc.arg(member_id) and n.kind = sqlc.arg(kind) and n.payload->>'event' = 'update_requested'
  and n.created_at > now() - interval '60 days'
  and not exists (select 1 from status_reports r where r.tenant_id = e.tenant_id and r.element_id = e.id and r.submitted_at >= n.created_at)
order by e.id, n.created_at desc;

-- name: StepHasDirectRole :one
select exists (select 1 from role_assignments where element_id = sqlc.arg(element_id)::uuid and member_id = sqlc.arg(member_id)::uuid)::boolean as direct;

-- name: StepRoleHolders :one
select coalesce(bool_or(sh.member_id = sqlc.arg(member_id)::uuid), false)::boolean as mine,
	coalesce(bool_or(sh.member_id is not null and sh.member_id <> sqlc.arg(member_id)::uuid), false)::boolean as others
from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
where sh.element_id = sqlc.arg(element_id)::uuid and r.key = any(sqlc.arg(roles)::text[]);

-- name: StepUnattended :one
select coalesce(not exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
	where sh.element_id = sqlc.arg(element_id)::uuid and r.key = any(sqlc.arg(roles)::text[])
	  and (sh.group_id is null or sh.group_id <> all(sqlc.arg(empty_groups)::uuid[]))), false)::boolean as unattended;

-- name: MemberHasStakes :one
select exists (select 1 from role_assignments where element_id is not null and (assignment_held(member_id, group_id, holder_unit_id, sqlc.arg(member_id)) or group_id = any(sqlc.arg(empty_groups)::uuid[])))::boolean as involved;

-- name: RequestTypeVersions :many
select distinct e.type_id::text as type_id, coalesce(e.process_version_id::text, '')::text as version
from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
where e.deleted_at is null and e.resolved_at is null and not e.is_draft
	and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	and e.id in (
		select element_id from role_assignments where element_id is not null and (assignment_held(member_id, group_id, holder_unit_id, sqlc.arg(member_id)) or group_id = any(sqlc.arg(empty_groups)::uuid[]))
	);

-- name: AdvanceCandidates :many
with candidati as materialized (
	select e.id, e.tenant_id, e.updated_at
	from elements e
	join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
	join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
	where e.deleted_at is null and e.resolved_at is null and not e.is_draft
		and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		and e.id in (
			select element_id from role_assignments where element_id is not null and (assignment_held(member_id, group_id, holder_unit_id, sqlc.arg(member_id)) or group_id = any(sqlc.arg(empty_groups)::uuid[]))
		)
	  and (coalesce(e.process_version_id::text, '') || ':' || lower(o.name)) = any(sqlc.arg(phases)::text[])
	order by e.updated_at, e.id limit 150
)
select e.id::text as id, coalesce(la.from_phase, '')::text as from_phase, coalesce(la.comment, '')::text as comment, coalesce(m.display_name, '')::text as by, case when la.at is null then null else la.at end as at
	from candidati e
	left join lateral (select a.removed->>'name' from_phase, a.added->>'comment' comment, a.actor_id, a.created_at at
		from activities a where a.tenant_id = e.tenant_id and a.element_id = e.id and a.kind = 'state'
		order by a.id desc limit 1) la on true
	left join members m on m.tenant_id = e.tenant_id and m.id = la.actor_id
	order by e.updated_at, e.id;

-- name: ProposedWorkPackages :many
select e.id::text as id, p.ref, p.title, p.id::text as project_id
from ext_work_package w
join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join options o on o.tenant_id = e.tenant_id and o.id = e.state_id and o.category = 'todo'
join elements p on p.tenant_id = w.tenant_id and p.id = w.project_id and p.deleted_at is null and p.resolved_at is null and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
join spaces pp on pp.tenant_id = p.tenant_id and pp.id = p.space_id
where exists (select 1 from role_assignments sh where sh.element_id = e.id and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)))
order by e.due_at nulls last, e.created_at limit 100;

-- name: LedTeamIDs :many
select id::text from org_units where kind = 'team' and manager_id = sqlc.arg(member_id)::uuid order by name;

-- name: DraftEvidence :many
select e.id::text as id, e.ref, e.title, coalesce(m.display_name, '')::text as uploaded_by, e.created_at
from ext_evidence x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join members m on m.tenant_id = x.tenant_id and m.id = x.created_by
where x.status = 'draft' and (x.created_by is distinct from sqlc.arg(member_id)::uuid or sqlc.arg(acts_as_admin)::boolean)
order by e.created_at limit 150;

-- name: BIAInReview :many
select e.id::text as id, e.ref, e.title, coalesce(c.title, '')::text as capability, coalesce(o.name, '')::text as state, e.updated_at
from ext_bia b
join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join options o on o.tenant_id = e.tenant_id and o.id = e.state_id and o.category = 'in_progress'
left join elements c on c.tenant_id = b.tenant_id and c.id = b.capability_id and c.deleted_at is null
order by e.updated_at limit 150;
