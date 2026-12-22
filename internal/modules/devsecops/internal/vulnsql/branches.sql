-- name: UpsertBranch :execrows
insert into branches (tenant_id, service_id, ref, kind, number, title, target, state, origin, commit, ahead, behind,
    is_default, environment, url, opened_at, last_at, source)
values (app_tenant(), sqlc.arg(service_id), sqlc.arg(ref), sqlc.arg(kind), nullif(sqlc.arg(number)::int, 0), sqlc.arg(title), sqlc.arg(target), sqlc.arg(state), sqlc.arg(origin),
  sqlc.arg(commit), sqlc.narg(ahead), sqlc.narg(behind), sqlc.arg(is_default), sqlc.arg(environment), sqlc.narg(url), sqlc.narg(opened_at), sqlc.arg(last_at), sqlc.arg(source))
on conflict (tenant_id, service_id, ref) do update set kind = excluded.kind, number = excluded.number, title = excluded.title, target = excluded.target,
    state = excluded.state, origin = excluded.origin, commit = coalesce(nullif(excluded.commit, ''), branches.commit), ahead = excluded.ahead, behind = excluded.behind,
    is_default = excluded.is_default or (branches.is_default and excluded.source <> 'connector'),
    environment = coalesce(nullif(excluded.environment, ''), branches.environment), url = coalesce(excluded.url, branches.url),
    opened_at = coalesce(excluded.opened_at, branches.opened_at), last_at = greatest(excluded.last_at, branches.last_at), source = excluded.source, received_at = now()
where branches.source = 'seen' or (excluded.last_at >= branches.last_at and (branches.source <> 'event' or excluded.source = 'event'));

-- name: CloseMissingBranches :execrows
update branches set state = 'closed', received_at = now()
where service_id = sqlc.arg(service_id) and source = sqlc.arg(source) and state in ('open', 'draft') and ref <> all(sqlc.arg(refs)::text[]);

-- name: SeeBranch :exec
insert into branches (tenant_id, service_id, ref, kind, number, target, commit, last_at, source)
values (app_tenant(), sqlc.arg(service_id), sqlc.arg(ref), sqlc.arg(kind), nullif(sqlc.arg(number)::int, 0), sqlc.arg(target), sqlc.arg(commit), sqlc.arg(last_at), 'seen')
on conflict (tenant_id, service_id, ref) do update set last_at = greatest(branches.last_at, excluded.last_at),
    commit = case when excluded.last_at >= branches.last_at and excluded.commit <> '' then excluded.commit else branches.commit end,
    target = case when branches.target = '' then excluded.target else branches.target end,
    number = coalesce(branches.number, excluded.number), kind = case when branches.source = 'seen' and excluded.kind = 'pull_request' then excluded.kind else branches.kind end;

-- name: CheckRunDone :one
select exists (select 1 from check_runs where service_id = sqlc.arg(service_id) and commit = sqlc.arg(commit) and run_id = sqlc.arg(run_id));

-- name: UpsertActiveCheckRun :one
insert into check_runs_active (tenant_id, service_id, commit, run_id, ref, url, status, checks, at)
values (app_tenant(), sqlc.arg(service_id), sqlc.arg(commit), sqlc.arg(run_id), sqlc.arg(ref), sqlc.narg(url), sqlc.arg(status), sqlc.arg(checks), sqlc.arg(at))
on conflict (tenant_id, service_id, commit, run_id) do update set ref = excluded.ref, url = coalesce(excluded.url, check_runs_active.url),
    status = excluded.status, checks = excluded.checks, at = excluded.at, received_at = now()
where check_runs_active.at <= excluded.at
returning id::text, (xmax = 0)::bool as created;

-- name: SetServiceStages :execrows
update services set stages = sqlc.arg(stages) where id = sqlc.arg(id) and stages <> sqlc.arg(stages)::jsonb;
