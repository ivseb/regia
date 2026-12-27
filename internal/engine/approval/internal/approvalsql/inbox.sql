-- name: RequestsOfElement :many
select rq.id, rq.stage, rq.status, rq.amount_cents, rq.requested_at, rq.closed_at, rq.subject, coalesce(rq.requested_by::text, '')::text as requested_by_id,
	m.display_name as requested_by, rq.due_at, rq.reminded_at
from approval_requests rq left join members m on m.tenant_id = rq.tenant_id and m.id = rq.requested_by
where rq.element_id = $1 order by rq.requested_at desc;

-- name: LooseRequest :many
select rq.id, rq.stage, rq.status, rq.amount_cents, rq.requested_at, rq.closed_at, rq.subject, coalesce(rq.requested_by::text, '')::text as requested_by_id,
	m.display_name as requested_by, rq.due_at, rq.reminded_at
from approval_requests rq left join members m on m.tenant_id = rq.tenant_id and m.id = rq.requested_by
where rq.id = $1 and rq.element_id is null order by rq.requested_at desc;

-- name: StepViews :many
select st.id, st.ordinal,
       coalesce(m.display_name, b.name, 'Gruppo ' || ag0.name, coalesce(r.name, st.approver_role_key) || coalesce(' · ' || (
         select string_agg(coalesce(am.display_name, 'gruppo ' || ag.name), ', ' order by coalesce(am.display_name, ag.name))
         from approval_step_assignees a
         left join members am on am.tenant_id = a.tenant_id and am.id = a.member_id
         left join groups ag on ag.tenant_id = a.tenant_id and ag.id = a.group_id
         where a.tenant_id = st.tenant_id and a.step_id = st.id), ''))::text as approver,
       st.decision, st.comment, st.conditions, d.display_name as decided_by, st.decided_at,
       coalesce(b.inline_decision, true)::boolean as inline_decision, coalesce(st.approver_level_from, '')::text as climbed_from, fu.name as climbed_from_unit
from approval_steps st
left join org_units fu on fu.tenant_id = st.tenant_id and fu.id = st.approver_level_from_unit_id
left join members m on m.tenant_id = st.tenant_id and m.id = st.approver_member_id
left join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id
left join roles r on r.tenant_id = st.tenant_id and r.key = st.approver_role_key
left join groups ag0 on ag0.tenant_id = st.tenant_id and ag0.id = st.approver_group_id
left join members d on d.tenant_id = st.tenant_id and d.id = st.decided_by
where st.request_id = $1 order by st.ordinal, st.id;

-- name: ScopeReviewPending :one
select exists(select from changes where element_id = $1 and scope_review <> '');

-- name: AssignedInbox :many
with who as (
	select sqlc.arg(member_id)::uuid as member_id
	union
	select d.from_member_id from delegations d
	where d.to_member_id = sqlc.arg(member_id)::uuid and d.scope in ('approvals', 'all') and now() between d.valid_from and d.valid_to
),
mine as (
	select a.step_id from approval_step_assignees a where a.member_id in (select member_id from who)
	union
	select a.step_id from approval_step_assignees a
	where a.group_id in (select member_groups(w.member_id) from who w)
	union
	select a.step_id from approval_step_assignees a
	where a.body_id in (select bm.body_id from governance_body_members bm where bm.voting and bm.member_id in (select member_id from who)
		union select bg.body_id from governance_body_groups bg where bg.voting and bg.group_id in (select member_groups(w.member_id) from who w))
)
select st.id as step_id, coalesce(e.id::text, '')::text as element_id, coalesce(e.ref, '')::text as element_key, coalesce(e.title, tm.display_name, rq.title)::text as title,
       rq.stage, rq.amount_cents, rq.requested_at,
       (rq.element_id is null or coalesce((select b.inline_decision from governance_bodies b where b.tenant_id = st.tenant_id and b.id = st.approver_body_id), true))::boolean as inline_decision,
       rq.subject, rq.timesheet_member_id as timesheet_member, (case when rq.timesheet_week is null then null else to_char(rq.timesheet_week, 'YYYY-MM-DD') end) as timesheet_week, coalesce(et.key, '')::text as element_type,
       x.excluded::boolean as excluded
from mine
join approval_steps st on st.id = mine.step_id and st.decision = 'pending'
	and not exists (select 1 from approval_step_signatures sg where sg.step_id = st.id and sg.member_id = sqlc.arg(member_id)::uuid)
join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.status = 'pending'
-- separazione dei passi, salvo che nell'organizzazione ci sia una sola persona attiva; chi amministra
-- li riceve lo stesso e li decide d'ufficio (ByAdmin)
cross join lateral (select ((select count(*) from members where status = 'active') > 1 and (exists (select from approval_requesters_barred(rq.id) b where b.member_id = sqlc.arg(member_id)::uuid)
	or exists (select 1 from approval_steps o where o.tenant_id = st.tenant_id and o.request_id = st.request_id and o.id <> st.id
		and o.decided_by = sqlc.arg(member_id)::uuid and o.meeting_id is null and o.decision not in ('pending', 'skipped')))) as excluded) x
left join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id
left join members tm on tm.tenant_id = rq.tenant_id and tm.id = rq.timesheet_member_id
where (not x.excluded or sqlc.arg(include_excluded)::boolean) and ((e.id is not null and conf_can_see(e.confidential_root_id, sqlc.arg(member_id)::uuid)) or rq.element_id is null)
  -- la variazione di un progetto chiuso o annullato non ha più oggetto: torna se il progetto si riapre
  and not (rq.subject = 'change_request' and e.resolved_at is not null)
  and not (et.key = 'change' and rq.stage = 'In autorizzazione'
   and exists(select from changes ch where ch.element_id = e.id and ch.scope_review <> ''))
  and (not sqlc.arg(changes_only)::boolean or et.key = 'change')
order by rq.requested_at, st.id
limit case when sqlc.arg(changes_only)::boolean then null else 500 end;

