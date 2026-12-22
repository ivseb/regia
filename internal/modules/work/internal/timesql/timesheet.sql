-- name: TimeSettings :one
select require_approval, approver_mode, approver_member_id as approver_id,
	case when true then (select display_name from members m where m.id = s.approver_member_id) end as approver,
	case when locked_until is null then null else to_char(locked_until, 'YYYY-MM-DD') end as locked_until, max_day_minutes
from time_settings s;

-- name: UpsertTimeSettings :exec
insert into time_settings (tenant_id, require_approval, approver_mode, approver_member_id, locked_until, max_day_minutes, updated_by)
values (app_tenant(), sqlc.arg(require_approval), sqlc.arg(approver_mode), sqlc.narg(approver_id), sqlc.narg(locked_until)::text::date, sqlc.arg(max_day_minutes), sqlc.narg(updated_by))
on conflict (tenant_id) do update set require_approval = excluded.require_approval, approver_mode = excluded.approver_mode,
  approver_member_id = excluded.approver_member_id, locked_until = excluded.locked_until, max_day_minutes = excluded.max_day_minutes,
  updated_by = excluded.updated_by, updated_at = now();

-- name: WeekStatus :one
select status from timesheets where member_id = sqlc.arg(member_id) and week_start = sqlc.arg(week)::date;

-- name: IsTeamLeadOf :one
select exists (select 1 from unit_members tm join org_units t on t.tenant_id = tm.tenant_id and t.id = tm.unit_id and t.kind = 'team'
	where tm.member_id = sqlc.arg(member_id)::uuid and t.manager_id = sqlc.arg(approver)::uuid and not t.archived);

-- name: MemberNames :many
select display_name from members where id::text = $1;

-- name: MemberNameByID :one
select display_name from members where id = $1;

-- name: TeamLeadNames :many
select distinct m.display_name from unit_members tm
join org_units t on t.tenant_id = tm.tenant_id and t.id = tm.unit_id and t.kind = 'team' and not t.archived
join members m on m.tenant_id = t.tenant_id and m.id = t.manager_id
where tm.member_id = sqlc.arg(member_id) and t.manager_id <> sqlc.arg(member_id) order by 1;

-- name: MemberHours :one
select display_name, weekly_hours::float8 as weekly_hours from members where id = $1;

-- name: WeekHeader :one
select t.status, t.comment, case when true then (select display_name from members m where m.id = t.decided_by) end as decided_by
from timesheets t where t.member_id = sqlc.arg(member_id) and t.week_start = sqlc.arg(week)::date;

-- name: WeekRows :many
select e.id::text as id, coalesce(e.ref, '') as key, e.title, t.key as type, coalesce(o.name, '') as state, coalesce(o.category, '') as category,
       (w.work_date - sqlc.arg(week)::date) as day, w.minutes, (e.assignee_id is not distinct from sqlc.arg(member_id)::uuid) as assigned, e.parent_id as parent,
       case when jsonb_typeof(e.fields->(sqlc.arg(estimate_field)::text)) = 'number' then (e.fields->>(sqlc.arg(estimate_field)::text))::float8::bigint end as estimate,
       coalesce((select sum(minutes) from work_logs x where x.element_id = e.id), 0)::bigint as logged
from (select element_id, work_date, sum(minutes)::int as minutes from work_logs
      where member_id = sqlc.arg(member_id)::uuid and work_date between sqlc.arg(week)::date and sqlc.arg(week)::date + 6 group by element_id, work_date) w
join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = app_tenant() and e.id = w.element_id
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
order by sp.key, e.number;

-- name: AssignedOpen :many
select e.id::text as id, coalesce(e.ref, '') as key, e.title, t.key as type, coalesce(o.name, '') as state
from elements e
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.module = 'work' and t.key <> 'sprint'
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.assignee_id = $1 and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft and coalesce(o.category, '') not in ('done', 'cancelled')
order by (coalesce(o.category, '') = 'in_progress') desc, e.updated_at desc limit 40;

-- name: WorkedLastWeek :many
select e.id::text as id, coalesce(e.ref, '') as key, e.title, t.key as type, coalesce(o.name, '') as state, p.minutes
from (select element_id, sum(minutes)::int as minutes from work_logs
      where member_id = sqlc.arg(member_id) and work_date between sqlc.arg(week)::date - 7 and sqlc.arg(week)::date - 1 group by element_id) p
join elements e on e.tenant_id = app_tenant() and e.id = p.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
order by p.minutes desc limit 40;

-- name: SubmitWeekRow :exec
insert into timesheets (tenant_id, member_id, week_start, status, minutes)
values (app_tenant(), sqlc.arg(member_id), sqlc.arg(week)::date, 'submitted', sqlc.arg(minutes))
on conflict (tenant_id, member_id, week_start) do update set status = 'submitted', minutes = excluded.minutes,
  submitted_at = now(), decided_by = null, decided_at = null, comment = null;

-- name: WithdrawWeek :execrows
delete from timesheets where member_id = sqlc.arg(member_id) and week_start = sqlc.arg(week)::date and status = 'submitted';

-- name: WeekIsSubmitted :one
select exists (select 1 from timesheets where member_id::text = sqlc.arg(member_id)::text and week_start = sqlc.arg(week)::text::date and status = 'submitted');

-- name: ReopenWeekRow :one
delete from timesheets where member_id::text = sqlc.arg(member_id)::text and week_start = sqlc.arg(week)::text::date and status = 'approved' returning correction_reason;

-- name: PendingWeeks :many
select t.member_id::text as member_id, m.display_name as member, to_char(t.week_start, 'YYYY-MM-DD') as week, t.minutes, to_char(t.submitted_at, 'YYYY-MM-DD"T"HH24:MI:SSTZH:TZM') as submitted_at,
       (m.weekly_hours * 60)::int as capacity
from timesheets t join members m on m.tenant_id = t.tenant_id and m.id = t.member_id
where t.status = 'submitted' and (t.member_id <> sqlc.arg(member_id)::uuid or sqlc.arg(acts_as_admin)::boolean) and (
  sqlc.arg(time_admin)::boolean or exists (
    select 1 from approval_requests rq
    join approval_steps st on st.tenant_id = rq.tenant_id and st.request_id = rq.id and st.decision = 'pending'
    join approval_step_assignees a on a.tenant_id = st.tenant_id and a.step_id = st.id
    where rq.subject = 'timesheet' and rq.status = 'pending' and rq.timesheet_member_id = t.member_id and rq.timesheet_week = t.week_start
      and a.member_id in (select sqlc.arg(member_id)::uuid union
            select d.from_member_id from delegations d where d.to_member_id = sqlc.arg(member_id)::uuid and d.scope in ('approvals', 'all')
              and now() between d.valid_from and d.valid_to)))
order by t.submitted_at limit 200;

-- name: PendingCorrections :many
select t.member_id::text as member_id, m.display_name as member, to_char(t.week_start, 'YYYY-MM-DD') as week, t.minutes,
       to_char(t.correction_requested_at, 'YYYY-MM-DD"T"HH24:MI:SSTZH:TZM') as submitted_at, (m.weekly_hours * 60)::int as capacity, t.correction_reason as correction
from timesheets t join members m on m.tenant_id = t.tenant_id and m.id = t.member_id
where t.status = 'approved' and t.correction_requested_at is not null
order by t.correction_requested_at limit 200;
