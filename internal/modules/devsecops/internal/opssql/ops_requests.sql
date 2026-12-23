-- name: OpsRequestDuplicate :one
select id from ops_requests where service_id = sqlc.arg(service_id) and kind = sqlc.arg(kind) and params_key = sqlc.arg(params_key)
  and ((status in ('checking','running') and updated_at + make_interval(hours => sqlc.arg(stale_hours)::int) > sqlc.arg(now))
    or (status = 'succeeded' and created_at + make_interval(mins => sqlc.arg(window_minutes)::int) > sqlc.arg(now)))
order by created_at desc limit 1;

-- name: OpsRequestRates :one
select count(*) filter (where service_id = sqlc.arg(service_id)) as per_service, count(*) as per_tenant from ops_requests
where created_at + interval '1 hour' > sqlc.arg(now) and status not in ('rejected','blocked');

-- name: NextOpsNumber :one
select (coalesce(max(number), 0) + 1)::int from ops_requests;

-- name: InsertOpsRequest :exec
insert into ops_requests (tenant_id, id, number, action_id, kind, service_id, application_element_id, finding_id, cve, package,
  environment_id, environment, params, params_key, status, reason, detail, engine, expected_ref, requested_by, via, created_at, updated_at, finished_at,
  dependency_update_id)
values (app_tenant(), sqlc.arg(id), sqlc.arg(number), sqlc.narg(action_id), sqlc.arg(kind), sqlc.arg(service_id), sqlc.narg(application_element_id), sqlc.narg(finding_id),
  sqlc.arg(cve), sqlc.arg(package), sqlc.narg(environment_id), sqlc.arg(environment), sqlc.arg(params), sqlc.arg(params_key), sqlc.arg(status), sqlc.arg(reason),
  sqlc.arg(detail), sqlc.arg(engine), sqlc.arg(expected_ref), sqlc.narg(requested_by), sqlc.arg(via), sqlc.arg(at), sqlc.arg(at), sqlc.narg(finished_at),
  sqlc.narg(dependency_update_id));

-- name: FinishOpsRequest :exec
update ops_requests set status = sqlc.arg(status), reason = sqlc.arg(reason), detail = sqlc.arg(detail), sha = sqlc.arg(sha), run_id = sqlc.arg(run_id),
  run_url = sqlc.narg(run_url), updated_at = sqlc.arg(at), finished_at = sqlc.narg(finished_at)
where id = sqlc.arg(id);

-- name: LockOpsRequest :one
select id, status, coalesce(application_element_id::text, '')::text as application_id from ops_requests where id::text = sqlc.arg(ref)::text or ('OP-' || number) = upper(sqlc.arg(ref)::text) for update;

-- name: ReportOpsStatus :exec
update ops_requests set status = sqlc.arg(status), reason = sqlc.arg(reason), detail = coalesce(nullif(sqlc.arg(detail)::text, ''), detail),
  run_url = coalesce(sqlc.narg(run_url)::text, run_url), updated_at = sqlc.arg(at), finished_at = sqlc.narg(finished_at)
where id = sqlc.arg(id);

-- name: LinkOpsFixAttempt :exec
update ops_requests set fix_attempt_id = sqlc.arg(attempt_id)::uuid,
  status = case when status in ('checking','running') then sqlc.arg(status)::text else status end,
  reason = case when status in ('checking','running') and sqlc.arg(status)::text = 'failed' then 'ci' else reason end,
  finished_at = case when status in ('checking','running') then sqlc.arg(at) else finished_at end,
  updated_at = greatest(updated_at, sqlc.arg(at))
where service_id = sqlc.arg(service_id) and kind = 'prepare_fix' and expected_ref <> '' and lower(expected_ref) = any(sqlc.arg(refs)::text[])
  and (fix_attempt_id is null or fix_attempt_id = sqlc.arg(attempt_id)::uuid);

-- name: LastOpsRequest :one
select id from ops_requests where service_id = $1 and kind = $2 and params_key = $3 order by created_at desc limit 1;
