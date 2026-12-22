-- name: WorkflowReadUnreadable :exec
insert into service_workflow_reads (tenant_id, service_id, status, reason, read_at) values (app_tenant(), sqlc.arg(service_id), 'unreadable', sqlc.arg(reason), sqlc.arg(read_at))
on conflict (tenant_id, service_id) do update set status = 'unreadable', reason = excluded.reason, read_at = excluded.read_at;

-- name: WorkflowsClear :exec
delete from service_workflows where service_id = sqlc.arg(service_id);

-- name: WorkflowAdd :exec
insert into service_workflows (tenant_id, id, service_id, external_id, name, path, state, url, triggers, jobs, updated_at)
values (app_tenant(), sqlc.arg(id), sqlc.arg(service_id), sqlc.arg(external_id), sqlc.arg(name), sqlc.arg(path), sqlc.arg(state), sqlc.arg(url), sqlc.arg(triggers), sqlc.arg(jobs), sqlc.narg(updated_at))
on conflict (tenant_id, service_id, external_id) do nothing;

-- name: WorkflowReadOk :exec
insert into service_workflow_reads (tenant_id, service_id, status, reason, read_at) values (app_tenant(), sqlc.arg(service_id), 'ok', '', sqlc.arg(read_at))
on conflict (tenant_id, service_id) do update set status = 'ok', reason = '', read_at = excluded.read_at;

-- name: PipelineServices :many
select s.id, s.name, s.repository from services s
where s.archived_at is null and s.application_element_id = any(sqlc.arg(applications)::uuid[]) order by s.name;

-- name: WorkflowReads :many
select service_id, status, reason, read_at from service_workflow_reads where service_id = any(sqlc.arg(services)::uuid[]);

-- name: WorkflowsOfServices :many
select service_id, name, path, state, url, triggers, jobs, updated_at from service_workflows
where service_id = any(sqlc.arg(services)::uuid[]) order by lower(name), path;
