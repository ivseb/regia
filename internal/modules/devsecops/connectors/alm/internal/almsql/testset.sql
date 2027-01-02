-- name: TestSets :many
select s.id::text as id, coalesce(s.integration_id::text, '')::text as integration_id, s.project, s.external_id, s.name, s.folder, s.status, s.cycle, s.release,
  s.change_number, e.ref, s.url, s.source_updated_at,
  count(i.id) as planned, count(i.id) filter (where i.status = 'passed') as passed, count(i.id) filter (where i.status = 'failed') as failed,
  count(i.id) filter (where i.status = 'blocked') as blocked, count(i.id) filter (where i.status = 'not_completed') as not_completed,
  count(i.id) filter (where i.status = 'no_run') as no_run, count(i.id) filter (where i.status = 'na') as na,
  (select count(*) from test_defects d where d.open and s.id = any(d.test_set_ids)) as open_defects
from test_sets s
left join test_set_items i on i.tenant_id = s.tenant_id and i.test_set_id = s.id
left join elements e on e.tenant_id = s.tenant_id and e.id = s.application_element_id and e.deleted_at is null
left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where s.origin = 'alm'
  and (sqlc.narg(integration_id)::uuid is null or s.integration_id = sqlc.narg(integration_id)::uuid)
  and (sqlc.narg(change)::text is null or s.change_number in (
    select x from changes c, unnest(array_prepend(c.number, c.aliases)) x where c.number = sqlc.narg(change)::text or sqlc.narg(change)::text = any(c.aliases)
    union select sqlc.narg(change)::text))
group by s.tenant_id, s.id, e.ref
order by s.source_updated_at desc nulls last, s.name, s.id limit sqlc.arg(max_rows)::int offset sqlc.arg(row_offset)::int;

-- name: CountTestSets :one
select count(*) from test_sets s
where s.origin = 'alm'
  and (sqlc.narg(integration_id)::uuid is null or s.integration_id = sqlc.narg(integration_id)::uuid)
  and (sqlc.narg(change)::text is null or s.change_number in (
    select x from changes c, unnest(array_prepend(c.number, c.aliases)) x where c.number = sqlc.narg(change)::text or sqlc.narg(change)::text = any(c.aliases)
    union select sqlc.narg(change)::text));

-- name: KnownSetKeys :many
select source_key from test_sets where origin = 'alm' and source_key = any(sqlc.arg(keys)::text[]);

-- name: SetIDsByKeys :many
select source_key, id::text as id from test_sets where origin = 'alm' and source_key = any(sqlc.arg(keys)::text[]);

-- name: KnownTestNames :many
select distinct on (test_key) test_key, test_name from test_set_items where test_key = any(sqlc.arg(keys)::text[]) and test_name <> '';

-- name: UpsertTestSet :one
insert into test_sets (tenant_id, id, origin, integration_id, source_key, external_id, project, name, folder, status, change_number,
  repository_id, application_element_id, url, source_updated_at)
values (app_tenant(), sqlc.arg(id), 'alm', sqlc.arg(integration_id)::uuid, sqlc.arg(source_key), sqlc.arg(external_id), sqlc.arg(project), sqlc.arg(name),
  sqlc.arg(folder), sqlc.arg(status), sqlc.arg(change_number), sqlc.narg(repository_id), sqlc.narg(application_element_id), sqlc.arg(url), sqlc.narg(source_updated_at))
on conflict (tenant_id, origin, source_key) do update set name = excluded.name, folder = excluded.folder, status = excluded.status,
  change_number = case when sqlc.arg(keep_change)::bool then test_sets.change_number else excluded.change_number end,
  repository_id = excluded.repository_id, application_element_id = excluded.application_element_id, url = excluded.url,
  source_updated_at = excluded.source_updated_at, updated_at = now()
returning (xmax = 0)::bool as inserted;

-- name: ItemIDsByKeys :many
select source_key, id::text as id from test_set_items where source_key = any(sqlc.arg(keys)::text[]);

-- name: UpsertTestItem :exec
insert into test_set_items (tenant_id, id, test_set_id, source_key, test_key, test_name, status, raw_status, last_run_at, source_updated_at)
values (app_tenant(), sqlc.arg(id), sqlc.arg(test_set_id), sqlc.arg(source_key), sqlc.arg(test_key), sqlc.arg(test_name), sqlc.arg(status),
  sqlc.arg(raw_status), sqlc.narg(last_run_at), sqlc.narg(source_updated_at))
on conflict (tenant_id, test_set_id, source_key) do update set test_key = excluded.test_key,
  test_name = coalesce(nullif(excluded.test_name, ''), test_set_items.test_name), status = excluded.status, raw_status = excluded.raw_status,
  last_run_at = excluded.last_run_at, source_updated_at = excluded.source_updated_at, updated_at = now();

-- name: SetCycleKey :exec
update test_sets set cycle_key = sqlc.arg(cycle_key) where id = sqlc.arg(id) and cycle_key <> sqlc.arg(cycle_key);

-- name: DerivableSets :many
select id::text as id, cycle_key, release_key, cycle, release, change_number from test_sets
where origin = 'alm' and integration_id = sqlc.arg(integration_id)::uuid and project = sqlc.arg(project);

-- name: UpdateDerivedSet :exec
update test_sets set cycle = sqlc.arg(cycle), release_key = sqlc.arg(release_key), release = sqlc.arg(release), change_number = sqlc.arg(change_number),
  updated_at = now() where id = sqlc.arg(id);

-- name: UpsertTestRun :one
insert into test_runs (tenant_id, id, origin, integration_id, source_key, test_set_id, item_id, test_key, name, status, raw_status,
  executed_at, duration_seconds, tester, url, source_updated_at)
values (app_tenant(), sqlc.arg(id), 'alm', sqlc.arg(integration_id)::uuid, sqlc.arg(source_key), sqlc.narg(test_set_id), sqlc.narg(item_id), sqlc.arg(test_key),
  sqlc.arg(name), sqlc.arg(status), sqlc.arg(raw_status), sqlc.narg(executed_at), sqlc.narg(duration_seconds), sqlc.narg(tester), sqlc.arg(url),
  sqlc.narg(source_updated_at))
on conflict (tenant_id, origin, source_key) do update set test_set_id = excluded.test_set_id, item_id = excluded.item_id,
  test_key = excluded.test_key, name = excluded.name, status = excluded.status, raw_status = excluded.raw_status,
  executed_at = excluded.executed_at, duration_seconds = excluded.duration_seconds, tester = excluded.tester, url = excluded.url,
  source_updated_at = excluded.source_updated_at, updated_at = now()
returning (xmax = 0)::bool as inserted;

-- name: LinkedSetIDs :many
select distinct id from (
  select id::text as id from test_sets where origin = 'alm' and source_key = any(sqlc.arg(set_keys)::text[])
  union select test_set_id::text from test_set_items where source_key = any(sqlc.arg(item_keys)::text[])
  union select test_set_id::text from test_runs where origin = 'alm' and source_key = any(sqlc.arg(run_keys)::text[]) and test_set_id is not null) x;

-- name: UpsertDefect :exec
insert into test_defects (tenant_id, id, origin, integration_id, source_key, external_id, project, summary, status, open, severity, raw_severity,
  detected_cycle_key, detected_release_key, test_set_ids, url, source_updated_at)
values (app_tenant(), sqlc.arg(id), 'alm', sqlc.arg(integration_id)::uuid, sqlc.arg(source_key), sqlc.arg(external_id), sqlc.arg(project), sqlc.arg(summary),
  sqlc.arg(status), sqlc.arg(open), sqlc.arg(severity), sqlc.arg(raw_severity), sqlc.arg(detected_cycle_key), sqlc.arg(detected_release_key),
  sqlc.arg(test_set_ids)::uuid[], sqlc.arg(url), sqlc.narg(source_updated_at))
on conflict (tenant_id, origin, source_key) do update set summary = excluded.summary, status = excluded.status, open = excluded.open,
  severity = excluded.severity, raw_severity = excluded.raw_severity, detected_cycle_key = excluded.detected_cycle_key,
  detected_release_key = excluded.detected_release_key, test_set_ids = excluded.test_set_ids, url = excluded.url,
  source_updated_at = excluded.source_updated_at, updated_at = now();

-- name: LinkDefects :exec
update test_defects d set change_numbers = coalesce((
  select array_agg(distinct s.change_number order by s.change_number) from test_sets s
  where s.integration_id = d.integration_id and s.change_number <> '' and (s.id = any(d.test_set_ids)
    or (sqlc.arg(by_cycle)::bool and d.detected_cycle_key <> '' and s.cycle_key = d.detected_cycle_key)
    or (sqlc.arg(by_release)::bool and d.detected_release_key <> '' and s.release_key = d.detected_release_key))), '{}')
where d.integration_id = sqlc.arg(integration_id)::uuid;
