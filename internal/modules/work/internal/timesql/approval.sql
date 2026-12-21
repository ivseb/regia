-- name: ApproverPool :many
select m.id::text as id from members m
where m.status = 'active' and m.id <> sqlc.arg(member_id)::uuid and (
  (sqlc.arg(mode)::text = 'member' and m.id = sqlc.narg(approver_id)::uuid)
  or (sqlc.arg(mode)::text = 'team_lead' and m.id in (select t.manager_id from unit_members tm
        join org_units t on t.tenant_id = tm.tenant_id and t.id = tm.unit_id and t.kind = 'team'
        where tm.member_id = sqlc.arg(member_id)::uuid and not t.archived and t.manager_id is not null))
  or exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
        where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ro.permissions && array['*', 'tenant.admin', 'finance.write']
          and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id)))
order by m.display_name;

-- name: OpenTimesheetRequest :one
select timesheet_open_request(app_tenant(), sqlc.arg(member_id)::uuid, sqlc.arg(week)::text::date, sqlc.arg(approvers)::uuid[]) as id;

-- name: CloseTimesheetRequests :many
update approval_requests set status = sqlc.arg(status)::text, closed_at = now()
where subject = 'timesheet' and status = 'pending' and timesheet_member_id = sqlc.arg(member_id)::uuid and timesheet_week = sqlc.arg(week)::text::date returning id::text as id;

-- name: SkipPendingSteps :exec
update approval_steps set decision = 'skipped' where request_id = $1 and decision = 'pending';

-- name: RefreshAssignees :exec
select approval_refresh_assignees($1::uuid);

-- name: PendingStep :one
select rq.id::text as request_id, st.id::text as step_id from approval_requests rq
join approval_steps st on st.tenant_id = rq.tenant_id and st.request_id = rq.id and st.decision = 'pending'
where rq.subject = 'timesheet' and rq.status = 'pending' and rq.timesheet_member_id = sqlc.arg(member_id)::uuid and rq.timesheet_week = sqlc.arg(week)::text::date;

-- name: IsRequestApprover :one
select exists (
	select 1 from approval_requests rq
	join approval_steps st on st.tenant_id = rq.tenant_id and st.request_id = rq.id
	join approval_step_members pm on pm.tenant_id = st.tenant_id and pm.step_id = st.id
	where rq.subject = 'timesheet' and rq.timesheet_member_id = sqlc.arg(member_id)::uuid
	  and (sqlc.narg(week)::text::date is null or (rq.timesheet_week = sqlc.narg(week)::text::date and rq.status = 'pending'))
	  and pm.member_id in (select sqlc.arg(actor)::uuid union
	        select d.from_member_id from delegations d where d.to_member_id = sqlc.arg(actor)::uuid and d.scope in ('approvals', 'all')
	          and now() between d.valid_from and d.valid_to));

-- name: TimesheetOfRequest :one
select timesheet_member_id::text as member_id, to_char(timesheet_week, 'YYYY-MM-DD') as week from approval_requests where id = $1;

-- name: ApplyDecision :execrows
update timesheets set status = sqlc.arg(status)::text, decided_by = sqlc.arg(decided_by)::uuid, decided_at = now(), comment = sqlc.narg(comment)
where member_id::text = sqlc.arg(member_id)::text and week_start = sqlc.arg(week)::text::date and status = 'submitted';

-- name: AddStepApprover :exec
insert into approval_step_members (tenant_id, step_id, member_id) values (app_tenant(), sqlc.arg(step_id)::uuid, sqlc.arg(member_id)::uuid)
on conflict do nothing;

-- name: ApprovedByMe :one
select exists (select 1 from timesheets where member_id::text = sqlc.arg(member_id)::text and week_start = sqlc.arg(week)::text::date
	and status = 'approved' and decided_by = sqlc.arg(decided_by)::uuid);

-- name: ReopenAudience :many
select distinct x.id from (
  select decided_by::text as id from timesheets where member_id = sqlc.arg(member_id)::uuid and week_start = sqlc.arg(week)::text::date and decided_by is not null
  union all
  select t.manager_id::text from unit_members tm join org_units t on t.tenant_id = tm.tenant_id and t.id = tm.unit_id and t.kind = 'team'
  where sqlc.arg(mode)::text = 'team_lead' and tm.member_id = sqlc.arg(member_id)::uuid and not t.archived and t.manager_id is not null
  union all
  select sqlc.narg(approver_id)::text where sqlc.arg(mode)::text = 'member' and sqlc.narg(approver_id)::text is not null) x
join members m on m.id::text = x.id and m.status = 'active'
where x.id <> sqlc.arg(member_id)::text;

-- name: RequestCorrection :execrows
update timesheets set correction_reason = sqlc.arg(reason)::text, correction_requested_at = now()
where member_id = sqlc.arg(member_id)::uuid and week_start = sqlc.arg(week)::text::date and status = 'approved';

-- name: DeclineCorrection :one
update timesheets t set correction_reason = null, correction_requested_at = null
from (select correction_reason from timesheets where member_id::text = sqlc.arg(member_id)::text and week_start = sqlc.arg(week)::text::date for update) old
where t.member_id::text = sqlc.arg(member_id)::text and t.week_start = sqlc.arg(week)::text::date and t.status = 'approved' and t.correction_requested_at is not null
returning old.correction_reason;

-- name: CorrectionOf :one
select correction_reason, to_char(correction_requested_at, 'YYYY-MM-DD"T"HH24:MI:SSTZH:TZM') as requested_at from timesheets
where member_id::text = sqlc.arg(member_id)::text and week_start = sqlc.arg(week)::text::date and status = 'approved' and correction_requested_at is not null;

-- name: LockContacts :many
select m.display_name from members m
where m.status = 'active' and m.member_type = 'standard' and (
  m.id = (select updated_by from time_settings limit 1)
  or exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
      where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ro.permissions && array['*', 'tenant.admin', 'finance.write']
        and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id)))
order by (m.id = (select updated_by from time_settings limit 1)) desc nulls last, m.display_name limit 3;

-- name: AllMemberHours :many
select id::text as id, weekly_hours::float8 as weekly_hours from members where status <> 'anonymized';

-- name: TeamMemberHours :many
select tm.unit_id::text as team_id, tm.member_id::text as member_id, (m.weekly_hours::float8 * tm.allocation_pct / 100)::float8 as hours
from unit_members tm join org_units t on t.tenant_id = tm.tenant_id and t.id = tm.unit_id and t.kind = 'team'
join members m on m.tenant_id = tm.tenant_id and m.id = tm.member_id where m.status <> 'anonymized';

-- name: LedMembers :many
select distinct tm.member_id::text as id from unit_members tm join org_units t on t.tenant_id = tm.tenant_id and t.id = tm.unit_id and t.kind = 'team'
where t.manager_id = $1::uuid and not t.archived;
