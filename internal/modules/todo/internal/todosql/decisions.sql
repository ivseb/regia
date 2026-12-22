-- name: DecisionMetas :many
select st.id::text as step_id, rq.subject, coalesce(t.key, '')::text as type, coalesce(b.name, '')::text as body,
	coalesce((select v.rules from approval_policy_versions v where v.tenant_id = rq.tenant_id and v.policy_id = rq.policy_id and v.version = rq.policy_version),
	         (select p.rules from approval_policies p where p.id = rq.policy_id)) as rules
from approval_steps st
join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
left join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = rq.tenant_id and e.id = rq.element_id
left join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id
where st.id::text = any(sqlc.arg(step_ids)::text[]);

-- name: DecisionOpenReviews :many
select x.request_id::text as request_id, count(*)::bigint as open, (count(*) filter (where x.mandatory))::bigint as mandatory
from ext_review x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
where x.request_id::text = any(sqlc.arg(request_ids)::text[]) and x.stage not in ('concluded', 'cancelled') and x.superseded_by is null
group by x.request_id;

-- name: DecisionProposedRequirements :many
select x.request_id::text as request_id, count(*)::bigint as total
from ext_requirement x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
where x.request_id::text = any(sqlc.arg(request_ids)::text[]) and x.stage = 'proposed' group by x.request_id;

-- name: RequestSummaries :many
select id::text as id, left(btrim(regexp_replace(body_text, '\s+', ' ', 'g')), 240)::text as summary
from elements where id = any(sqlc.arg(element_ids)::uuid[]) and body_text <> '';

-- name: PendingChanges :many
select project_id::text as project_id, reason, case when proposed_end is null then null else to_char(proposed_end, 'YYYY-MM-DD') end as proposed_end, case when current_target is null then null else to_char(current_target, 'YYYY-MM-DD') end as current_target,
	proposed_budget_cents, current_budget_cents from ext_change_request
where status = 'pending' and (project_id = any(sqlc.arg(project_ids)::uuid[]) or element_id = any(sqlc.arg(project_ids)::uuid[]));

-- name: MemberHasImpacts :one
select exists(select 1 from delivery_impacts x
	left join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
	where (exists (select 1 from role_assignments sh join roles ro on ro.tenant_id = sh.tenant_id and ro.id = sh.role_id
	               where sh.element_id = x.element_id and sh.tenant_id=x.tenant_id and ro.key in ('team_lead', 'technical_analyst')
	                 and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)))
	       or t.manager_id = sqlc.arg(member_id)
	       or exists (select 1 from unit_members tm where tm.tenant_id = t.tenant_id and tm.unit_id = t.id and tm.member_id = sqlc.arg(member_id))))::boolean as involved;

-- name: TeamImpactRows :many
with mine as materialized (
	select x.tenant_id,x.element_id,x.application_id,x.request_id,x.change_kind,x.team_id,x.estimate_effort_days,t.name team_name from delivery_impacts x
	left join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
	where (exists (select 1 from role_assignments sh join roles ro on ro.tenant_id = sh.tenant_id and ro.id = sh.role_id
	               where sh.element_id = x.element_id and sh.tenant_id=x.tenant_id and ro.key in ('team_lead', 'technical_analyst')
	                 and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)))
	       or t.manager_id = sqlc.arg(member_id)
	       or exists (select 1 from unit_members tm where tm.tenant_id = t.tenant_id and tm.unit_id = t.id and tm.member_id = sqlc.arg(member_id)))
)
select e.id::text as id, e.ref, e.title, coalesce(o.name, '')::text as state, r.ref as request_key, r.title as request_title, ap.title as application,
	       x.change_kind, case when true then x.team_id::text end as team_id, x.team_name,
	       case when true then x.estimate_effort_days::float8 end as effort_days,
	       case when e.start_at is null then null else to_char(e.start_at, 'YYYY-MM-DD') end as from_date,
	       case when e.due_at is null then null else to_char(e.due_at, 'YYYY-MM-DD') end as to_date
from mine x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join elements r on r.tenant_id = x.tenant_id and r.id = x.request_id and r.deleted_at is null and (r.confidential_root_id is null or conf_viewer_ok(r.confidential_root_id))
join spaces rs on rs.tenant_id = r.tenant_id and rs.id = r.space_id
join options ro on ro.tenant_id = r.tenant_id and ro.id = r.state_id
join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id

where o.name = any(sqlc.arg(states)::text[])
  -- La valutazione d'impatto di una richiesta conclusa o respinta non è più una cosa da fare.
  and r.resolved_at is null and ro.category not in ('done', 'cancelled')
order by e.due_at nulls last, e.created_at
limit 100;

-- name: UnsubmittedWeeks :many
select to_char(date_trunc('week', l.work_date), 'YYYY-MM-DD') as wk, sum(l.minutes)::int as minutes
from work_logs l
where l.member_id = sqlc.arg(member_id) and l.work_date >= sqlc.arg(monday)::text::date - 42 and l.work_date < sqlc.arg(monday)::text::date + 7
group by wk
having not exists (select 1 from timesheets t where t.member_id = sqlc.arg(member_id) and to_char(t.week_start, 'YYYY-MM-DD') = to_char(date_trunc('week', min(l.work_date)), 'YYYY-MM-DD')
                   and t.status in ('submitted', 'approved'))
   and sum(l.minutes) > 0
order by wk;

-- name: WeekDayMinutes :many
select (work_date - sqlc.arg(week)::text::date)::int as day, sum(minutes)::int as minutes from work_logs
where member_id = sqlc.arg(member_id)::uuid and work_date >= sqlc.arg(week)::text::date and work_date < sqlc.arg(week)::text::date + 7 group by 1;
