-- name: ProposalBodies :many
select b.id::text as id, b.name, coalesce(sec.display_name, ch.display_name, '')::text as decider,
       case when b.secretary_id is not null then 'secretary' else 'chair' end::text as decider_role, nm.id::text as next_meeting_id, nm.scheduled_at as next_meeting_at
from governance_bodies b
left join members sec on sec.tenant_id = b.tenant_id and sec.id = b.secretary_id
left join members ch on ch.tenant_id = b.tenant_id and ch.id = b.chair_id
join lateral (select m.id, m.scheduled_at from meetings m where m.tenant_id = b.tenant_id and m.body_id = b.id
    and m.status in ('planned', 'convened') and m.scheduled_at >= now() order by m.scheduled_at limit 1) nm on true
where not b.archived order by b.name;

-- name: ElementProposals :many
select p.id::text as id, p.body_id::text as body_id, b.name as body, p.ask, p.status, coalesce(pb.display_name, '')::text as proposed_by, p.created_at,
       coalesce(sec.display_name, ch.display_name, '')::text as decider, case when b.secretary_id is not null then 'secretary' else 'chair' end::text as decider_role,
       p.meeting_id, m.scheduled_at as meeting_at, coalesce(rb.display_name, '')::text as resolved_by, p.resolved_at, p.resolved_note,
       coalesce(p.proposed_by::text, '')::text as proposed_by_id
from meeting_proposals p
join governance_bodies b on b.tenant_id = p.tenant_id and b.id = p.body_id
left join members pb on pb.tenant_id = p.tenant_id and pb.id = p.proposed_by
left join members sec on sec.tenant_id = b.tenant_id and sec.id = b.secretary_id
left join members ch on ch.tenant_id = b.tenant_id and ch.id = b.chair_id
left join meetings m on m.tenant_id = p.tenant_id and m.id = p.meeting_id
left join members rb on rb.tenant_id = p.tenant_id and rb.id = p.resolved_by
where p.element_id = sqlc.arg(element_id) order by (p.status = 'open') desc, p.created_at desc;

-- name: ProposalBody :one
select name, secretary_id, chair_id, archived from governance_bodies where id = sqlc.arg(id);

-- name: BodyHasUpcomingMeeting :one
select exists (select 1 from meetings where body_id = sqlc.arg(body_id) and status in ('planned', 'convened') and scheduled_at >= now());

-- name: CreateProposal :one
insert into meeting_proposals (tenant_id, element_id, body_id, proposed_by, ask)
values (app_tenant(), sqlc.arg(element_id), sqlc.arg(body_id), sqlc.narg(proposed_by)::uuid, sqlc.arg(ask)) returning id::text;

-- name: LockProposal :one
select p.id::text as id, p.element_id::text as element_id, p.body_id::text as body_id, b.name as body, p.ask, p.status, p.proposed_by, b.secretary_id, b.chair_id
from meeting_proposals p join governance_bodies b on b.tenant_id = p.tenant_id and b.id = p.body_id
where p.id = sqlc.arg(id) for update of p;

-- name: LockProposalWithdraw :one
select p.element_id::text as element_id, p.body_id::text as body_id, b.name as body, p.status, p.proposed_by, b.secretary_id, b.chair_id
from meeting_proposals p join governance_bodies b on b.tenant_id = p.tenant_id and b.id = p.body_id
join elements e on e.tenant_id = p.tenant_id and e.id = p.element_id
where p.id = sqlc.arg(id) for update of p;

-- name: NextBodyMeeting :one
select id::text from meetings where body_id = sqlc.arg(body_id) and status in ('planned', 'convened') and scheduled_at >= now()
order by scheduled_at limit 1;

-- name: ElementOnAgenda :one
select exists (select 1 from meeting_items where meeting_id = sqlc.arg(meeting_id) and element_id = sqlc.arg(element_id));

-- name: SetItemAsk :exec
update meeting_items set ask = sqlc.arg(ask) where meeting_id = sqlc.arg(meeting_id) and element_id = sqlc.arg(element_id);

-- name: ProposalAdded :exec
update meeting_proposals set status = 'added', meeting_id = sqlc.arg(meeting_id), resolved_by = sqlc.narg(resolved_by)::uuid, resolved_at = now() where id = sqlc.arg(id);

-- name: ProposalDeclined :exec
update meeting_proposals set status = 'declined', resolved_by = sqlc.narg(resolved_by)::uuid, resolved_at = now(), resolved_note = sqlc.arg(note) where id = sqlc.arg(id);

-- name: ProposalWithdrawn :exec
update meeting_proposals set status = 'withdrawn', resolved_by = sqlc.narg(resolved_by)::uuid, resolved_at = now() where id = sqlc.arg(id);
