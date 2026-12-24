-- name: ReportByID :one
select r.id::text as id, r.element_id::text as element_id, coalesce(e.ref, '')::text as element_key, e.title as element_title, r.period_start, r.period_end, r.status,
    r.overall, coalesce(r.schedule, 'green')::text as schedule, coalesce(r.cost, 'green')::text as cost, coalesce(r.scope, 'green')::text as scope, coalesce(r.risk, 'green')::text as risk,
    r.summary, r.data, r.author_id, au.display_name as author, r.submitted_at, r.acknowledged_by, ak.display_name as acknowledger, r.acknowledged_at,
    r.version, r.created_at, r.updated_at,
    case when true then (select p.id::text from status_reports p where p.element_id = r.element_id and p.status = 'submitted' and p.period_end < r.period_end
        order by p.period_end desc limit 1) end as prev_id
from status_reports r
join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = r.tenant_id and e.id = r.element_id
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join members au on au.tenant_id = r.tenant_id and au.id = r.author_id
left join members ak on ak.tenant_id = r.tenant_id and ak.id = r.acknowledged_by
where r.id = sqlc.arg(id)::uuid;

-- name: LatestSubmittedReport :one
select r.id::text as id, r.element_id::text as element_id, coalesce(e.ref, '')::text as element_key, e.title as element_title, r.period_start, r.period_end, r.status,
    r.overall, coalesce(r.schedule, 'green')::text as schedule, coalesce(r.cost, 'green')::text as cost, coalesce(r.scope, 'green')::text as scope, coalesce(r.risk, 'green')::text as risk,
    r.summary, r.data, r.author_id, au.display_name as author, r.submitted_at, r.acknowledged_by, ak.display_name as acknowledger, r.acknowledged_at,
    r.version, r.created_at, r.updated_at,
    case when true then (select p.id::text from status_reports p where p.element_id = r.element_id and p.status = 'submitted' and p.period_end < r.period_end
        order by p.period_end desc limit 1) end as prev_id
from status_reports r
join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = r.tenant_id and e.id = r.element_id
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join members au on au.tenant_id = r.tenant_id and au.id = r.author_id
left join members ak on ak.tenant_id = r.tenant_id and ak.id = r.acknowledged_by
where r.element_id = sqlc.arg(element_id)::uuid and r.status = 'submitted' order by r.period_end desc limit 1;

-- name: ListReports :many
select r.id::text as id, r.element_id::text as element_id, coalesce(e.ref, '')::text as element_key, e.title as element_title, r.period_start, r.period_end, r.status,
    r.overall, coalesce(r.schedule, 'green')::text as schedule, coalesce(r.cost, 'green')::text as cost, coalesce(r.scope, 'green')::text as scope, coalesce(r.risk, 'green')::text as risk,
    r.summary, r.data, r.author_id, au.display_name as author, r.submitted_at, r.acknowledged_by, ak.display_name as acknowledger, r.acknowledged_at,
    r.version, r.created_at, r.updated_at,
    case when true then (select p.id::text from status_reports p where p.element_id = r.element_id and p.status = 'submitted' and p.period_end < r.period_end
        order by p.period_end desc limit 1) end as prev_id
from status_reports r
join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = r.tenant_id and e.id = r.element_id
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join members au on au.tenant_id = r.tenant_id and au.id = r.author_id
left join members ak on ak.tenant_id = r.tenant_id and ak.id = r.acknowledged_by
where r.element_id = sqlc.arg(element_id)::uuid and (r.status = 'submitted' or sqlc.arg(include_drafts)::bool) order by r.period_end desc;

-- name: ReportSchedule :one
select frequency, next_due, last_overall, last_period_end from status_report_schedules where element_id = $1;

-- name: ProjectOfRequest :one
select pr.project_id::text from project_requests pr
join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id and p.deleted_at is null and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
left join options o on o.tenant_id = p.tenant_id and o.id = p.state_id
where pr.request_id = $1
order by (coalesce(o.category, '') = 'cancelled'), pr.carries_request_scope desc, pr.created_at, pr.project_id limit 1;

-- name: ProjectSummary :one
select e.ref, e.title, (select count(*) from status_reports r where r.element_id = e.id and r.status = 'submitted') as submitted
from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = $1;

-- name: LastSubmittedPeriodEnd :one
select case when true then (select max(period_end) from status_reports where element_id = sqlc.arg(element_id)::uuid and status = 'submitted' and period_end < sqlc.arg(before)) end as last_end;

-- name: LastPeriodEnd :one
select case when true then (select max(period_end) from status_reports where element_id = $1) end as last_end;

-- name: CountDraftReports :one
select count(*) from status_reports where element_id = $1 and status = 'draft';

-- name: ReportPeriodTaken :one
select exists (select 1 from status_reports where element_id = sqlc.arg(element_id)::uuid and period_end = sqlc.arg(period_end));

-- name: CreateReport :exec
insert into status_reports (tenant_id, id, element_id, period_start, period_end, status, overall, schedule, cost, scope, risk,
    summary, data, author_id)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(element_id)::uuid, sqlc.narg(period_start), sqlc.arg(period_end), 'draft', sqlc.arg(overall), sqlc.arg(schedule),
    sqlc.arg(cost), sqlc.arg(scope), sqlc.arg(risk), sqlc.arg(summary), sqlc.arg(data), sqlc.narg(author_id));

-- name: LockReport :exec
select 1 from status_reports where id = $1 for update;

-- name: UpdateReport :exec
update status_reports set period_start = sqlc.narg(period_start), period_end = sqlc.arg(period_end), overall = sqlc.arg(overall),
    schedule = sqlc.arg(schedule), cost = sqlc.arg(cost), scope = sqlc.arg(scope), risk = sqlc.arg(risk),
    summary = sqlc.arg(summary), version = version + 1, updated_at = now()
where id = sqlc.arg(id)::uuid;

-- name: RefreshReportData :exec
update status_reports set data = sqlc.arg(data), version = version + 1, updated_at = now() where id = sqlc.arg(id)::uuid;

-- name: DeleteDraftReport :exec
delete from status_reports where id = $1 and status = 'draft';

-- name: SubmitReport :exec
update status_reports set status = 'submitted', submitted_at = now(), author_id = coalesce(author_id, sqlc.narg(author_id)),
    version = version + 1, updated_at = now() where id = sqlc.arg(id)::uuid;

-- name: ScheduleFrequency :one
select frequency from status_report_schedules where element_id = $1;

-- name: RecordSubmission :exec
insert into status_report_schedules (tenant_id, element_id, next_due, last_report_id, last_overall, last_period_end, updated_by, updated_at)
values (app_tenant(), sqlc.arg(element_id)::uuid, sqlc.narg(next_due), sqlc.arg(report_id)::uuid, sqlc.arg(overall), sqlc.arg(period_end), sqlc.narg(updated_by), now())
on conflict (tenant_id, element_id) do update set
    next_due = case when status_report_schedules.last_period_end is null or excluded.last_period_end >= status_report_schedules.last_period_end
                    then excluded.next_due else status_report_schedules.next_due end,
    last_report_id = case when status_report_schedules.last_period_end is null or excluded.last_period_end >= status_report_schedules.last_period_end
                    then excluded.last_report_id else status_report_schedules.last_report_id end,
    last_overall = case when status_report_schedules.last_period_end is null or excluded.last_period_end >= status_report_schedules.last_period_end
                    then excluded.last_overall else status_report_schedules.last_overall end,
    last_period_end = greatest(status_report_schedules.last_period_end, excluded.last_period_end),
    reminded_for = null, updated_by = excluded.updated_by, updated_at = now();

-- name: AcknowledgeReport :exec
update status_reports set acknowledged_by = sqlc.arg(member_id)::uuid, acknowledged_at = now() where id = sqlc.arg(id)::uuid;

-- name: SetReportSchedule :exec
insert into status_report_schedules (tenant_id, element_id, frequency, next_due, updated_by, updated_at)
values (app_tenant(), sqlc.arg(element_id)::uuid, sqlc.narg(frequency), sqlc.narg(next_due), sqlc.narg(updated_by), now())
on conflict (tenant_id, element_id) do update set frequency = excluded.frequency,
    next_due = case when sqlc.arg(set_next_due)::bool then excluded.next_due else status_report_schedules.next_due end,
    reminded_for = null, updated_by = excluded.updated_by, updated_at = now();
