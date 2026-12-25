-- name: ListBodies :many
select b.id, b.name, b.kind, b.description, b.chair_id, c.display_name as chair, b.secretary_id, sec.display_name as secretary,
       b.quorum, b.approval_limit_cents, b.inline_decision, b.auto_agenda, b.sample_size, b.archived, b.ratify_offsession,
       b.bookable, b.slot_minutes, b.outcome_days, b.calendar_by,
       (select count(distinct coalesce(rq.element_id, rq.id)) from approval_step_assignees a
          join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id and st.decision = 'pending'
          join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.status = 'pending'
          where a.tenant_id = b.tenant_id and a.body_id = b.id)::bigint as pending,
       case when true then (select min(m.scheduled_at) from meetings m where m.tenant_id = b.tenant_id and m.body_id = b.id
          and m.status in ('planned','convened') and m.scheduled_at >= now() - interval '12 hours') end as next_meeting
from governance_bodies b
left join members c on c.tenant_id = b.tenant_id and c.id = b.chair_id
left join members sec on sec.tenant_id = b.tenant_id and sec.id = b.secretary_id
where sqlc.arg(archived)::bool or not b.archived
order by b.archived, b.name;

-- name: AwayNow :many
select distinct on (d.from_member_id) d.from_member_id::text as member_id,
       to_char(d.valid_to at time zone coalesce((select t.default_timezone from tenants t where t.id = d.tenant_id), 'Europe/Rome'), 'YYYY-MM-DD')::text as until, m.display_name as substitute
from delegations d join members m on m.tenant_id = d.tenant_id and m.id = d.to_member_id
where d.valid_from <= now() and d.valid_to > now()
order by d.from_member_id, d.valid_to desc;

-- name: BodyMembers :many
select bm.member_id, m.display_name, bm.voting from governance_body_members bm
join members m on m.tenant_id = bm.tenant_id and m.id = bm.member_id
where bm.body_id = sqlc.arg(body_id) order by m.display_name;

-- name: BodyGroups :many
select bg.group_id, g.name, bg.voting, (select count(*) from group_effective_members(bg.group_id))::int as members
from governance_body_groups bg join groups g on g.tenant_id = bg.tenant_id and g.id = bg.group_id
where bg.body_id = sqlc.arg(body_id) order by lower(g.name);

-- name: EffectiveMembers :many
select e.member_id::text as member_id, m.display_name, e.voting::bool as voting, case when true then g.name end as via_group
from body_effective_members(sqlc.arg(body_id)::uuid) e
join members m on m.id = e.member_id and m.status = 'active'
left join groups g on g.id = e.via_group
order by m.display_name;

-- name: LockBodyForPatch :one
select name, kind, description, coalesce(chair_id::text, '')::text as chair_id, coalesce(secretary_id::text, '')::text as secretary_id,
       quorum, approval_limit_cents, archived from governance_bodies where id::text = sqlc.arg(id)::text for update;

-- name: DirectMembers :many
select member_id::text as member_id, voting from governance_body_members where body_id = sqlc.arg(body_id);

-- name: MemberIsActive :one
select exists (select 1 from members where id::text = sqlc.arg(id)::text and status = 'active');

-- name: ClearBodyMembers :exec
delete from governance_body_members where body_id = sqlc.arg(body_id);

-- name: AddBodyMember :exec
insert into governance_body_members (tenant_id, body_id, member_id, voting) values (app_tenant(), sqlc.arg(body_id), sqlc.arg(member_id), sqlc.arg(voting));

-- name: ClearBodyGroups :exec
delete from governance_body_groups where body_id = sqlc.arg(body_id);

-- name: AddBodyGroup :exec
insert into governance_body_groups (tenant_id, body_id, group_id, voting)
select app_tenant(), sqlc.arg(body_id), g.id, sqlc.arg(voting) from groups g where g.id::text = sqlc.arg(group_id)::text;

-- name: CountBodyGroups :one
select count(*) from governance_body_groups where body_id = sqlc.arg(body_id);

-- name: CountVotingMembers :one
select count(*) from body_effective_members(sqlc.arg(body_id)::uuid) where voting;

-- name: UpdateBody :exec
update governance_bodies set name = sqlc.arg(name), kind = sqlc.arg(kind), description = sqlc.arg(description), chair_id = sqlc.narg(chair_id)::uuid,
    secretary_id = sqlc.narg(secretary_id)::uuid, quorum = sqlc.narg(quorum),
    approval_limit_cents = sqlc.narg(approval_limit_cents), archived = sqlc.arg(archived), inline_decision = coalesce(sqlc.narg(inline_decision), inline_decision),
    auto_agenda = coalesce(sqlc.narg(auto_agenda), auto_agenda), sample_size = coalesce(sqlc.narg(sample_size), sample_size),
    ratify_offsession_from = case when sqlc.narg(ratify_offsession)::boolean is true and not ratify_offsession then now()
                                  when sqlc.narg(ratify_offsession)::boolean is false then null else ratify_offsession_from end,
    ratify_offsession = coalesce(sqlc.narg(ratify_offsession), ratify_offsession),
    bookable = coalesce(sqlc.narg(bookable), bookable), slot_minutes = coalesce(sqlc.narg(slot_minutes), slot_minutes), outcome_days = coalesce(sqlc.narg(outcome_days), outcome_days),
    calendar_by = coalesce(sqlc.narg(calendar_by), calendar_by)
where id = sqlc.arg(id);

-- name: InsertBody :exec
insert into governance_bodies (tenant_id, id, name, kind, description, chair_id, secretary_id, quorum, approval_limit_cents, archived, inline_decision,
    auto_agenda, sample_size, ratify_offsession, ratify_offsession_from, bookable, slot_minutes, outcome_days, calendar_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(name), sqlc.arg(kind), sqlc.arg(description), sqlc.narg(chair_id)::uuid, sqlc.narg(secretary_id)::uuid, sqlc.narg(quorum),
    sqlc.narg(approval_limit_cents), sqlc.arg(archived), coalesce(sqlc.narg(inline_decision), true), coalesce(sqlc.narg(auto_agenda), false), coalesce(sqlc.narg(sample_size), 0),
    coalesce(sqlc.narg(ratify_offsession), false), case when sqlc.narg(ratify_offsession)::boolean is true then now() end, coalesce(sqlc.narg(bookable), false),
    coalesce(sqlc.narg(slot_minutes), 30), coalesce(sqlc.narg(outcome_days), 10), coalesce(sqlc.narg(calendar_by), 'members'));
