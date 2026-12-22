-- name: ListElementOrigins :many
select o.source_key, e.id::text as id, e.version, t.key as type_key from import_origins o
join elements e on e.tenant_id = o.tenant_id and e.id = o.target_id and e.deleted_at is null
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
where o.system = sqlc.arg(system)::text and o.kind = 'element' and o.source_key = any(sqlc.arg(keys)::text[]);

-- name: ListOriginKeys :many
select source_key from import_origins
where system = sqlc.arg(system)::text and kind = sqlc.arg(kind)::text and source_key = any(sqlc.arg(keys)::text[]);

-- name: ListLiveElementIDsByOrigin :many
select o.source_key, e.id::text as id from import_origins o
join elements e on e.tenant_id = o.tenant_id and e.id = o.target_id and e.deleted_at is null
where o.system = sqlc.arg(system)::text and o.kind = 'element' and o.source_key = any(sqlc.arg(keys)::text[]);

-- name: CountOtherActiveSprints :one
select count(*) from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'sprint'
join options o on o.tenant_id = e.tenant_id and o.id = e.state_id and o.category = 'in_progress'
where e.space_id = sqlc.arg(space_id)::uuid and e.deleted_at is null and not (e.id = any(sqlc.arg(sprint_ids)::uuid[]));

-- name: ListSpaceNumbers :many
select e.number, coalesce(o.source_key, '')::text as source_key from elements e
left join import_origins o on o.tenant_id = e.tenant_id and o.target_id = e.id and o.kind = 'element'
where e.space_id = sqlc.arg(space_id)::uuid and e.number is not null;

-- name: UpsertSprintOrigin :exec
insert into import_origins (tenant_id, system, kind, source_key, target_id, run_id, last_run_id)
values (app_tenant(), sqlc.arg(system), 'element', sqlc.arg(source_key), sqlc.arg(target_id), sqlc.arg(run_id), sqlc.arg(run_id))
on conflict (tenant_id, system, kind, source_key) do update set target_id = excluded.target_id, last_run_id = excluded.last_run_id,
  run_id = case when import_origins.target_id = excluded.target_id then import_origins.run_id else excluded.run_id end, written_at = now();

-- name: UpsertElementOrigins :exec
insert into import_origins (tenant_id, system, kind, source_key, target_id, run_id, last_run_id, written_version, written_at)
select app_tenant(), sqlc.arg(system)::text, 'element', k, t, sqlc.arg(run_id)::uuid, sqlc.arg(run_id)::uuid, v, now()
from unnest(sqlc.arg(keys)::text[], sqlc.arg(target_ids)::uuid[], sqlc.arg(versions)::int[]) as x(k, t, v)
on conflict (tenant_id, system, kind, source_key) do update set last_run_id = excluded.last_run_id, written_version = excluded.written_version,
  written_at = now(), run_id = case when import_origins.target_id = excluded.target_id then import_origins.run_id else excluded.run_id end,
  target_id = excluded.target_id;

-- name: UpsertCommentOrigins :exec
insert into import_origins (tenant_id, system, kind, source_key, target_id, run_id, last_run_id)
select app_tenant(), sqlc.arg(system)::text, 'comment', k, t, sqlc.arg(run_id)::uuid, sqlc.arg(run_id)::uuid
from unnest(sqlc.arg(keys)::text[], sqlc.arg(target_ids)::uuid[]) as x(k, t)
on conflict (tenant_id, system, kind, source_key) do update set target_id = excluded.target_id, run_id = excluded.run_id, last_run_id = excluded.last_run_id;

-- name: UpsertWorklogOrigins :exec
insert into import_origins (tenant_id, system, kind, source_key, target_id, run_id, last_run_id)
select app_tenant(), sqlc.arg(system)::text, 'work_log', k, t, sqlc.arg(run_id)::uuid, sqlc.arg(run_id)::uuid
from unnest(sqlc.arg(keys)::text[], sqlc.arg(target_ids)::uuid[]) as x(k, t)
on conflict (tenant_id, system, kind, source_key) do update set target_id = excluded.target_id, run_id = excluded.run_id, last_run_id = excluded.last_run_id;

-- name: SaveImportCreated :exec
insert into import_created (tenant_id, run_id, kind, target_id)
select app_tenant(), sqlc.arg(run_id)::uuid, k, t from unnest(sqlc.arg(kinds)::text[], sqlc.arg(target_ids)::uuid[]) as x(k, t)
on conflict do nothing;

-- name: SaveImportDataset :exec
insert into import_datasets (tenant_id, run_id, content, size_bytes) values (app_tenant(), sqlc.arg(run_id), sqlc.arg(content), sqlc.arg(size_bytes)::bigint)
on conflict (tenant_id, run_id) do update set content = excluded.content, size_bytes = excluded.size_bytes;

-- name: GetImportDataset :one
select content from import_datasets where run_id = sqlc.arg(run_id)::uuid;
