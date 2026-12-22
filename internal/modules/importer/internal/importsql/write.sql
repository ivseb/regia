-- name: LockElementFields :many
select id::text as id, fields from elements where id = any(sqlc.arg(ids)::uuid[]) for update;

-- name: DeleteIndexedValues :exec
delete from element_values v using elements e, type_fields tf
where e.id = any(sqlc.arg(ids)::uuid[]) and v.element_id = e.id and tf.type_id = e.type_id and tf.space_id is null and v.field_id = tf.field_id;

-- name: InsertImportActivities :exec
insert into activities (tenant_id, element_id, actor_id, kind, field_key, added)
select app_tenant(), e, sqlc.narg(actor_id)::uuid, 'import', k, a::jsonb
from unnest(sqlc.arg(element_ids)::uuid[], sqlc.arg(kinds)::text[], sqlc.arg(added)::text[]) as x(e, k, a);

-- name: DeletePlannedRelations :exec
delete from relations where type_id = sqlc.arg(type_id) and source_id = any(sqlc.arg(source_ids)::uuid[]);

-- name: InsertPlannedRelations :many
insert into relations (tenant_id, id, type_id, source_id, target_id, created_by)
select app_tenant(), gen_random_uuid(), sqlc.arg(type_id)::uuid, s, t, sqlc.narg(actor_id)::uuid
from unnest(sqlc.arg(sources)::uuid[], sqlc.arg(targets)::uuid[]) as x(s, t)
on conflict do nothing returning id::text as id;

-- name: InsertLinkRelations :many
insert into relations (tenant_id, id, type_id, source_id, target_id, created_by)
select app_tenant(), gen_random_uuid(), ty, s, t, sqlc.narg(actor_id)::uuid
from unnest(sqlc.arg(type_ids)::uuid[], sqlc.arg(sources)::uuid[], sqlc.arg(targets)::uuid[]) as x(ty, s, t)
where not exists (select 1 from relations r where r.type_id = x.ty and r.source_id = x.t and r.target_id = x.s
                  and not (select directed from relation_types where id = x.ty))
on conflict do nothing returning id::text as id;

-- name: InsertWorkLogs :exec
insert into work_logs (tenant_id, id, element_id, member_id, work_date, minutes, activity_type, text, created_by)
select app_tenant(), id, e, m, d, mi, 'work', nullif(tx, ''), sqlc.narg(actor_id)::uuid
from unnest(sqlc.arg(ids)::uuid[], sqlc.arg(element_ids)::uuid[], sqlc.arg(member_ids)::uuid[], sqlc.arg(days)::date[], sqlc.arg(minutes)::int[], sqlc.arg(texts)::text[]) as x(id, e, m, d, mi, tx);

-- name: AttachmentExists :one
select exists (select 1 from attachments where element_id = sqlc.arg(element_id)::uuid and name = sqlc.arg(name)::text
  and size_bytes = sqlc.arg(size_bytes)::bigint and removed_at is null);

-- name: InsertAttachment :exec
insert into attachments (tenant_id, id, element_id, author_id, name, mime_type, size_bytes, sha256, storage_key, width, height, created_at)
values (app_tenant(), sqlc.arg(id), sqlc.arg(element_id), sqlc.narg(author_id), sqlc.arg(name), sqlc.arg(mime_type), sqlc.arg(size_bytes), sqlc.arg(sha256),
  sqlc.arg(storage_key), sqlc.narg(width), sqlc.narg(height), sqlc.arg(created_at));
