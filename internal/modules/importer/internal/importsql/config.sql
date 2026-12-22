-- name: InsertRelationType :execrows
insert into relation_types (tenant_id, id, key, outward_name, inward_name, directed, is_system)
values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(outward_name), sqlc.arg(inward_name), sqlc.arg(directed), false)
on conflict do nothing;

-- name: GetRelationTypeID :one
select id::text as id from relation_types where key = sqlc.arg(key)::text;

-- name: RaiseSpaceNextNumber :exec
update spaces set next_number = greatest(next_number, sqlc.arg(next_number)::bigint) where id = sqlc.arg(id);

-- name: ReserveSpaceNumbers :one
update spaces set next_number = next_number + sqlc.arg(count)::bigint where id = sqlc.arg(id) returning (next_number - sqlc.arg(count)::bigint)::bigint as first;

-- name: InsertServiceMember :exec
insert into members (tenant_id, id, display_name, member_type, status) values (app_tenant(), sqlc.arg(id), sqlc.arg(display_name), 'service', 'active');

-- name: GetOptionSetUsage :one
select count(*), coalesce(max(ordinal) + 1, 0)::int as next_ordinal from options where option_set_id = sqlc.arg(option_set_id)::uuid and not archived;

-- name: InsertOption :execrows
insert into options (tenant_id, id, option_set_id, name, ordinal) values (app_tenant(), sqlc.arg(id), sqlc.arg(option_set_id), sqlc.arg(name), sqlc.arg(ordinal)::int)
on conflict do nothing;

-- name: GetOptionIDByName :one
select id::text as id from options where option_set_id = sqlc.arg(option_set_id)::uuid and lower(name) = lower(sqlc.arg(name)::text);

-- name: UpdateSprintElement :exec
update elements set title = sqlc.arg(title), state_id = sqlc.arg(state_id)::uuid, start_at = sqlc.narg(start_at), due_at = sqlc.narg(due_at),
  resolved_at = sqlc.narg(resolved_at), version = version + 1, updated_by = sqlc.narg(updated_by), updated_at = now()
where id = sqlc.arg(id);

-- name: UpdateSprintDates :exec
update ext_sprint set started_at = coalesce(started_at, sqlc.narg(started_at)), closed_at = sqlc.narg(closed_at) where element_id = sqlc.arg(element_id);

-- name: InsertSprintElement :exec
insert into elements (tenant_id, id, space_id, type_id, number, title, state_id, start_at, due_at, resolved_at, process_version_id, created_by, updated_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(space_id), sqlc.arg(type_id), sqlc.arg(number)::bigint, sqlc.arg(title), sqlc.arg(state_id)::uuid, sqlc.narg(start_at), sqlc.narg(due_at),
  sqlc.narg(resolved_at), sqlc.narg(process_version_id), sqlc.narg(actor_id), sqlc.narg(actor_id));

-- name: InsertSprintDates :exec
insert into ext_sprint (tenant_id, element_id, goal, started_at, closed_at) values (app_tenant(), sqlc.arg(element_id), sqlc.arg(goal), sqlc.narg(started_at), sqlc.narg(closed_at));

-- name: EnableImportMode :exec
select set_config('app.import', 'on', true);
