-- name: VulnExceptionsOfSteps :many
select st.id::text as step_id, x.id::text as exception_id, x.number, x.reason, x.compensating, to_char(x.until, 'YYYY-MM-DD') as until,
	coalesce(m.display_name, '')::text as requested_by,
	(select count(*) from findings f where f.tenant_id = x.tenant_id and f.exception_id = x.id)::int as total
from approval_steps st
join vuln_exceptions x on x.tenant_id = st.tenant_id and x.approval_request_id = st.request_id
left join members m on m.tenant_id = x.tenant_id and m.id = x.requested_by
where st.id = any(sqlc.arg(step_ids)::uuid[]);

-- name: VulnExceptionFindings :many
select exc, id, cve, pkg, severity from (
		select f.exception_id::text as exc, f.id::text as id, coalesce(f.cve, '')::text as cve, coalesce(f.package, '')::text as pkg, f.severity,
		       row_number() over (partition by f.exception_id order by case f.severity when 'critical' then 4 when 'high' then 3 when 'medium' then 2 else 1 end desc, f.cve, f.id) as n
		from findings f where f.exception_id = any(sqlc.arg(exception_ids)::uuid[])) t
	where n <= 8 order by exc, n;

-- name: DecisionRequesters :many
select st.id::text as step_id, coalesce(m.display_name, '')::text as requested_by from approval_steps st
join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
left join members m on m.tenant_id = rq.tenant_id and m.id = rq.requested_by
where st.id::text = any(sqlc.arg(step_ids)::text[]);

-- name: DecisionOverrides :many
select st.id::text as step_id, coalesce(app.title, '')::text as application, o.environment, coalesce(o.version, '')::text as version, o.reason, o.hours
from approval_steps st join gate_overrides o on o.tenant_id = st.tenant_id and o.approval_request_id = st.request_id
left join elements app on app.tenant_id = o.tenant_id and app.id = o.application_element_id
where st.id::text = any(sqlc.arg(step_ids)::text[]);

-- name: DecisionExceptions :many
select st.id::text as step_id, coalesce(rq.title, '')::text as requirement, x.reason, x.compensating, to_char(x.expires_on, 'YYYY-MM-DD') as until
from approval_steps st join ext_exception x on x.tenant_id = st.tenant_id and x.approval_request_id = st.request_id
left join elements rq on rq.tenant_id = x.tenant_id and rq.id = x.requirement_id
where st.id::text = any(sqlc.arg(step_ids)::text[]);

-- name: DecisionTransfers :many
select st.id::text as step_id, t.reason from approval_steps st
join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.element_id is null
join allocation_transfers t on t.tenant_id = rq.tenant_id and t.approval_request_id = rq.id
where st.id::text = any(sqlc.arg(step_ids)::text[]);

-- name: DecisionPhaseGates :many
select st.id::text as step_id, ph.name, coalesce((select nx.name from plan_phases nx where nx.project_id = ph.project_id and nx.ordinal > ph.ordinal order by nx.ordinal limit 1), '')::text as next_phase,
		coalesce(de.title, '')::text as document, coalesce(d.status = 'accepted', false)::boolean as approved
from approval_steps st join plan_phases ph on ph.tenant_id = st.tenant_id and ph.gate_request_id = st.request_id
left join ext_deliverable d on d.tenant_id = ph.tenant_id and d.plan_phase_id = ph.id and d.internal and d.status <> 'cancelled'
left join elements de on de.tenant_id = d.tenant_id and de.id = d.element_id and de.deleted_at is null
where st.id::text = any(sqlc.arg(step_ids)::text[]) order by de.number;

-- name: DueReports :many
select e.id::text as id, e.ref, e.title, to_char(sc.next_due, 'YYYY-MM-DD') as due,
       exists (select 1 from status_reports sr where sr.element_id = e.id and sr.status = 'draft')::boolean as draft
from status_report_schedules sc
join elements e on e.tenant_id = sc.tenant_id and e.id = sc.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.resolved_at is null
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where o.name = any(sqlc.arg(phases)::text[]) and sc.next_due is not null and coalesce(sc.frequency, sqlc.arg(frequency)::text) <> 'off'
  and sc.next_due - sqlc.arg(reminder_days)::int <= sqlc.arg(today)::text::date
  and exists (select 1 from role_assignments sh join roles ro on ro.tenant_id = sh.tenant_id and ro.id = sh.role_id
              where sh.element_id = e.id and ro.key in ('project_manager', 'demand_manager')
                and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)))
order by sc.next_due limit 100;

-- name: NextMeeting :one
select m.scheduled_at, b.name, m.title
from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id and not b.archived
where m.status in ('planned', 'convened') and m.scheduled_at >= now()
  and (not sqlc.arg(mine)::boolean or m.body_id in (
        select bm.body_id from governance_body_members bm where bm.member_id = sqlc.arg(member_id)
        union select bg.body_id from governance_body_groups bg where bg.group_id in (select member_groups(sqlc.arg(member_id)))
        union select b2.id from governance_bodies b2 where b2.chair_id = sqlc.arg(member_id) or b2.secretary_id = sqlc.arg(member_id)))
order by m.scheduled_at limit 1;
