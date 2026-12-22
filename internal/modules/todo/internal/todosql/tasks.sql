-- name: RiskItems :many
with mine as (
	select sh.element_id, r.key, sh.member_id is not null personal
	from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
	where r.key in ('risk_owner', 'risk_committee') and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)))
select e.id::text as id, e.ref, e.title, coalesce(o.name, '')::text as phase, coalesce(o.category, '')::text as category,
       x.treatment, x.treatment_due, x.review_due, coalesce(x.acceptance_stage, '')::text as acceptance_stage,
       coalesce(rm.display_name, '')::text as reporter, e.created_at, e.updated_at,
       exists (select 1 from mine where mine.element_id = e.id and mine.key = 'risk_owner')::boolean as is_owner,
       exists (select 1 from mine where mine.element_id = e.id and mine.key = 'risk_committee')::boolean as is_committee,
       exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
               where sh.element_id = e.id and r.key = 'risk_owner')::boolean as has_owner
from ext_risk x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and e.resolved_at is null and not e.is_draft
     and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join members rm on rm.tenant_id = e.tenant_id and rm.id = coalesce(e.reporter_id, e.created_by)
where e.id in (select element_id from mine)
order by e.created_at limit 300;

-- name: MeetingItems :many
select m.id::text as id, m.title, b.name as body, m.status, m.scheduled_at, m.held_at,
       b.chair_id is not distinct from sqlc.arg(member_id)::uuid as is_chair, b.secretary_id is not distinct from sqlc.arg(member_id)::uuid as is_secretary,
       (select count(*) from meeting_items i where i.tenant_id = m.tenant_id and i.meeting_id = m.id)::int as items,
       coalesce(btrim(m.minutes_text), '') <> '' as has_minutes,
       (select count(*) from meeting_items i where i.tenant_id = m.tenant_id and i.meeting_id = m.id and not i.proposed)::int
         + (select count(*) from meeting_bookings k where k.tenant_id = m.tenant_id and k.meeting_id = m.id and k.status = 'booked')::int as own
from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id and not b.archived
where (b.chair_id = sqlc.arg(member_id)::uuid or b.secretary_id = sqlc.arg(member_id)::uuid) and m.status in ('planned', 'convened', 'held')
order by m.scheduled_at limit 100;

-- name: CommitteeProposals :many
select p.id::text as id, e.ref, e.title, b.name as body, p.ask, coalesce(pb.display_name, '')::text as proposed_by, p.created_at,
       coalesce(nm.id::text, '')::text as next_meeting_id, coalesce(to_char(nm.scheduled_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '')::text as next_meeting_at
from meeting_proposals p
join governance_bodies b on b.tenant_id = p.tenant_id and b.id = p.body_id and not b.archived
join elements e on e.tenant_id = p.tenant_id and e.id = p.element_id and e.deleted_at is null
     and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join members pb on pb.tenant_id = p.tenant_id and pb.id = p.proposed_by
left join lateral (select m.id, m.scheduled_at from meetings m where m.tenant_id = b.tenant_id and m.body_id = b.id
     and m.status in ('planned', 'convened') and m.scheduled_at >= now() order by m.scheduled_at limit 1) nm on true
where p.status = 'open' and (b.secretary_id = sqlc.arg(member_id)::uuid or (b.secretary_id is null and b.chair_id = sqlc.arg(member_id)::uuid))
order by p.created_at;

-- name: ProjectToSetUp :one
select p.id::text as id, p.ref, p.title
from project_requests pr
join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id and p.deleted_at is null and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
join spaces s on s.tenant_id = p.tenant_id and s.id = p.space_id
join options o on o.tenant_id = p.tenant_id and o.id = p.state_id and o.category = 'todo'
where pr.request_id = sqlc.arg(request_id) and (
  not exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'project_manager'
              where sh.element_id = p.id)
  or not exists (select 1 from ext_work_package w where w.tenant_id = p.tenant_id and w.project_id = p.id
                 union all select 1 from ext_plan_activity a where a.tenant_id = p.tenant_id and a.project_id = p.id
                 union all select 1 from ext_milestone mi where mi.tenant_id = p.tenant_id and mi.project_id = p.id))
order by p.created_at limit 1;

-- name: ProjectOfRequest :one
select p.id::text as id, p.ref, p.title
from project_requests pr
join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id and p.deleted_at is null and p.resolved_at is null
     and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
where pr.request_id = sqlc.arg(request_id)
order by p.created_at limit 1;
