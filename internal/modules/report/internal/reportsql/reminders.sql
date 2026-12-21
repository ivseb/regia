-- name: TenantIDs :many
select id::text from tenants;

-- name: ScheduleRequests :exec
insert into status_report_schedules (tenant_id, element_id, next_due)
select app_tenant(), e.id, sqlc.arg(first)::date
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = sqlc.arg(request_type)::text
join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft and e.resolved_at is null and o.name = any(sqlc.arg(phases)::text[])
  and not exists (select 1 from project_requests pr where pr.request_id = e.id)
on conflict (tenant_id, element_id) do nothing;

-- name: ScheduleProjects :exec
insert into status_report_schedules (tenant_id, element_id, next_due)
select app_tenant(), e.id, sqlc.arg(first)::date
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = sqlc.arg(project_type)::text
join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft and e.resolved_at is null and o.category = 'in_progress'
on conflict (tenant_id, element_id) do nothing;

-- name: DueSchedules :many
select sc.element_id, sc.next_due
from status_report_schedules sc
join elements e on e.tenant_id = sc.tenant_id and e.id = sc.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.resolved_at is null
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where ((t.key = sqlc.arg(request_type)::text and o.name = any(sqlc.arg(phases)::text[]) and not exists (select 1 from project_requests pr where pr.request_id = e.id))
       or (t.key = sqlc.arg(project_type)::text and o.category = 'in_progress'))
  and sc.next_due is not null and coalesce(sc.frequency, sqlc.arg(frequency)::text) <> 'off'
  and sc.next_due - sqlc.arg(reminder_days)::int <= sqlc.arg(today)::date and sc.reminded_for is distinct from sc.next_due
for update of sc skip locked;

-- name: MarkReminded :exec
update status_report_schedules set reminded_for = next_due where element_id = $1;

-- name: RoleHolders :many
select sh.member_id, sh.group_id from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
where sh.element_id = sqlc.arg(element_id)::uuid and r.key = sqlc.arg(role_key)::text;
