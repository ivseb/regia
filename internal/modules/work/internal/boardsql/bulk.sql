-- name: InsertBulkCommand :exec
insert into bulk_commands (tenant_id, id, member_id, summary, commands, changes)
values (app_tenant(), sqlc.arg(id), sqlc.arg(member_id)::uuid, sqlc.arg(summary)::text, sqlc.arg(commands)::jsonb, sqlc.arg(changes)::jsonb);

-- name: BulkDeleteFacts :one
select (select count(*) from elements where parent_id = sqlc.arg(element_id)::uuid and deleted_at is null)::int as children,
       (select count(*) from work_logs where element_id = sqlc.arg(element_id)::uuid)::int as logs;

-- name: SoftDeleteElement :exec
update elements set deleted_at = now(), version = version + 1, updated_by = sqlc.narg(updated_by)::uuid where id = sqlc.arg(id);

-- name: RestoreElement :execrows
update elements set deleted_at = null, version = version + 1, updated_by = sqlc.narg(updated_by)::uuid
where id::text = sqlc.arg(id)::text and deleted_at is not null;

-- name: SharedTagID :one
select id from tags where owner_id is null and lower(name) = lower(sqlc.arg(name)::text);

-- name: InsertTag :exec
insert into tags (tenant_id, id, name) values (app_tenant(), sqlc.arg(id), sqlc.arg(name)::text);

-- name: AddElementTag :execrows
insert into element_tags (tenant_id, element_id, tag_id) values (app_tenant(), sqlc.arg(element_id), sqlc.arg(tag_id)::uuid) on conflict do nothing;

-- name: RemoveElementTag :execrows
delete from element_tags where element_id = sqlc.arg(element_id) and tag_id::text = sqlc.arg(tag_id)::text;

-- name: PlannedSprintOf :one
select r.target_id from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(relation_key)::text
where r.source_id = sqlc.arg(element_id) limit 1;

-- name: LastBulkCommand :one
select id, summary, created_at, changes from bulk_commands
where member_id = sqlc.arg(member_id)::uuid order by created_at desc limit 1;

-- name: BulkCommandUndoneAt :one
select undone_at from bulk_commands where id::text = sqlc.arg(id)::text;

-- name: BulkCommandChanges :one
select changes from bulk_commands where id::text = sqlc.arg(id)::text for update;

-- name: MarkBulkUndone :exec
update bulk_commands set undone_at = now() where id::text = sqlc.arg(id)::text;

-- name: ActiveMembers :many
select id, display_name as name from members where status = 'active' and member_type = 'standard' order by display_name;

-- name: OpenSprintChoices :many
select e.id, e.ref::text as key, e.title, coalesce(o.name, '')::text as state
from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'sprint'
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and coalesce(o.category, '') not in ('done', 'cancelled')
  and (sqlc.narg(space_key)::text is null or sp.key = sqlc.narg(space_key)::text) and not sqlc.arg(requests)::boolean
order by coalesce(o.category, '') = 'in_progress' desc, e.start_at nulls last, e.number limit 100;

-- name: SharedTagNames :many
select name from tags where owner_id is null order by lower(name) limit 300;
