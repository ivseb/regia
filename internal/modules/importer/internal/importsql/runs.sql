-- name: ListImportRuns :many
select r.id::text as id, coalesce(r.source, '')::text as source, r.file_name, r.status, r.profile_id, p.name as profile_name,
  coalesce(r.rows_total, 0)::int as rows_total, coalesce(r.rows_ok, 0)::int as rows_ok, coalesce(r.rows_error, 0)::int as rows_error,
  r.analysis, r.mapping, r.progress, r.report, r.errors, r.space_id, sp.key as space_key,
  m.display_name as created_by_name, r.created_at, r.started_at, r.finished_at, r.heartbeat_at
from import_runs r
left join import_profiles p on p.tenant_id = r.tenant_id and p.id = r.profile_id
left join spaces sp on sp.tenant_id = r.tenant_id and sp.id = r.space_id
left join members m on m.tenant_id = r.tenant_id and m.id = r.created_by
where r.target = sqlc.arg(target)::text order by r.created_at desc limit 50;

-- name: GetImportRun :one
select r.id::text as id, coalesce(r.source, '')::text as source, r.file_name, r.status, r.profile_id, p.name as profile_name,
  coalesce(r.rows_total, 0)::int as rows_total, coalesce(r.rows_ok, 0)::int as rows_ok, coalesce(r.rows_error, 0)::int as rows_error,
  r.analysis, r.mapping, r.progress, r.report, r.errors, r.space_id, sp.key as space_key,
  m.display_name as created_by_name, r.created_at, r.started_at, r.finished_at, r.heartbeat_at
from import_runs r
left join import_profiles p on p.tenant_id = r.tenant_id and p.id = r.profile_id
left join spaces sp on sp.tenant_id = r.tenant_id and sp.id = r.space_id
left join members m on m.tenant_id = r.tenant_id and m.id = r.created_by
where r.id = sqlc.arg(id)::uuid and r.target = sqlc.arg(target)::text;

-- name: LockImportRun :one
select status, coalesce(source, '')::text as source, heartbeat_at from import_runs
where id = sqlc.arg(id)::uuid and target = sqlc.arg(target)::text for update;

-- name: CountOtherRunningImports :one
select count(*) from import_runs where target = sqlc.arg(target)::text and status = 'running' and id <> sqlc.arg(id)::uuid;

-- name: InsertImportRun :exec
insert into import_runs (tenant_id, id, target, source, file_name, file_sha256, status, rows_total, analysis, mapping, created_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(target), sqlc.arg(source)::text, sqlc.arg(file_name), sqlc.arg(file_sha256), sqlc.arg(status),
  sqlc.arg(rows_total)::int, sqlc.arg(analysis)::jsonb, sqlc.arg(mapping)::jsonb, sqlc.narg(created_by));

-- name: SetRunReadingProgress :exec
update import_runs set progress = sqlc.arg(progress), connection = sqlc.arg(connection) where id = sqlc.arg(id);

-- name: GetRunConnection :one
select connection from import_runs where id::text = sqlc.arg(id)::text and target = sqlc.arg(target)::text;

-- name: UpdateRunProgress :exec
update import_runs set progress = sqlc.arg(progress), heartbeat_at = now() where id = sqlc.arg(id);

-- name: FailRunReading :exec
update import_runs set status = 'failed', finished_at = now(), progress = sqlc.arg(progress) where id = sqlc.arg(id);

-- name: FinishRunReading :exec
update import_runs set status = 'pending', analysis = sqlc.arg(analysis), mapping = sqlc.arg(mapping), rows_total = sqlc.arg(rows_total)::int,
  progress = sqlc.arg(progress) where id = sqlc.arg(id);

-- name: SaveRunMapping :exec
update import_runs set mapping = sqlc.arg(mapping), analysis = sqlc.arg(analysis), status = 'pending', rows_total = sqlc.arg(rows_total)::int
where id = sqlc.arg(id);

-- name: SaveRunPreview :exec
update import_runs set status = 'preview', dry_run = true, report = sqlc.arg(report), errors = sqlc.arg(errors),
  rows_ok = sqlc.arg(rows_ok)::int, rows_error = sqlc.arg(rows_error)::int where id = sqlc.arg(id);

-- name: GetRunMapping :one
select mapping from import_runs where id = sqlc.arg(id);

-- name: MarkRunRunning :exec
update import_runs set status = 'running', dry_run = false, started_at = coalesce(started_at, now()),
  heartbeat_at = now(), finished_at = null, progress = sqlc.arg(progress) where id = sqlc.arg(id);

-- name: MarkRunRollingBack :exec
update import_runs set status = 'running', heartbeat_at = now(), progress = sqlc.arg(progress) where id = sqlc.arg(id);

-- name: FailRun :exec
update import_runs set status = 'failed', finished_at = now(),
  progress = progress || jsonb_build_object('message', sqlc.arg(message)::text) where id = sqlc.arg(id);

-- name: FailRollbackRun :exec
update import_runs set status = 'failed', progress = progress || jsonb_build_object('message', sqlc.arg(message)::text)
where id = sqlc.arg(id);

-- name: SetRunSpace :exec
update import_runs set space_id = sqlc.arg(space_id)::uuid where id = sqlc.arg(id);

-- name: FinishRun :exec
update import_runs set status = 'done', finished_at = now(), report = sqlc.arg(report), errors = sqlc.arg(errors), rows_ok = sqlc.arg(rows_ok)::int,
  rows_error = sqlc.arg(rows_error)::int, progress = sqlc.arg(progress), heartbeat_at = now() where id = sqlc.arg(id);

-- name: GetRunReport :one
select coalesce(report, '{}')::jsonb as report from import_runs where id = sqlc.arg(id);

-- name: FinishRollback :exec
update import_runs set status = 'rolled_back', finished_at = now(), report = sqlc.arg(report), heartbeat_at = now(),
  progress = sqlc.arg(progress) where id = sqlc.arg(id);

-- name: SetRunProfile :exec
update import_runs set profile_id = sqlc.arg(profile_id)::uuid where id = sqlc.arg(id);
