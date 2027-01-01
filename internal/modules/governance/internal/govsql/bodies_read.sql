-- name: BodiesOfMember :many
select b.id::text as id, b.name, b.kind,
       case when b.chair_id = sqlc.arg(member_id)::uuid then 'chair' when b.secretary_id = sqlc.arg(member_id)::uuid then 'secretary' else 'member' end::text as role
from governance_bodies b
where not b.archived and (b.chair_id = sqlc.arg(member_id)::uuid or b.secretary_id = sqlc.arg(member_id)::uuid
   or exists (select 1 from governance_body_members bm where bm.tenant_id = b.tenant_id and bm.body_id = b.id and bm.member_id = sqlc.arg(member_id)::uuid)
   or exists (select 1 from governance_body_groups bg where bg.tenant_id = b.tenant_id and bg.body_id = b.id and bg.group_id in (select member_groups(sqlc.arg(member_id)::uuid))))
order by case when b.chair_id = sqlc.arg(member_id)::uuid then 0 when b.secretary_id = sqlc.arg(member_id)::uuid then 1 else 2 end, b.name;

-- name: BodyKindCount :one
select b.kind, (select count(*)::int from governance_bodies x where x.kind = b.kind and not x.archived) as same_kind
from governance_bodies b where b.id = sqlc.arg(id);

-- name: BodyPolicies :many
select p.id::text as policy_id, p.name, coalesce(t.name, '')::text as type_name, p.stage, coalesce(t.key, '')::text as type_key,
    case when jsonb_path_exists(p.rules, '$.rules[*].steps[*].approvers[*] ? (@.body == $v)', jsonb_build_object('v', sqlc.arg(body_id)::text)) then false else true end as by_kind
from approval_policies p left join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
where p.active and (
    jsonb_path_exists(p.rules, '$.rules[*].steps[*].approvers[*] ? (@.body == $v)', jsonb_build_object('v', sqlc.arg(body_id)::text))
    or jsonb_path_exists(p.rules, '$.rules[*].steps[*].approvers[*] ? (@.body == $k)', jsonb_build_object('k', sqlc.arg(kind)::text)))
order by coalesce(t.name, ''), p.stage, p.name;

-- name: BodyOpenSteps :one
select count(distinct coalesce(rq.element_id, rq.id))::int from approval_step_assignees a
join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id and st.decision = 'pending'
join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.status = 'pending'
where a.body_id = sqlc.arg(body_id);

-- name: BodyUpcomingMeetings :many
select scheduled_at from meetings where body_id = sqlc.arg(body_id) and status in ('planned', 'convened') and scheduled_at >= now() order by scheduled_at;
