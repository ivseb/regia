-- name: AttachmentsOfElement :many
select a.id::text as id, a.element_id::text as element_id, case when true then a.comment_id::text end as comment_id, case when true then a.author_id::text end as author_id, coalesce(m.display_name, 'Utente rimosso')::text as author_name, a.name, a.mime_type,
	a.size_bytes, a.sha256, a.width, a.height, a.created_at
from attachments a left join members m on m.tenant_id = a.tenant_id and m.id = a.author_id
where a.element_id = sqlc.arg(element_id)::uuid and a.removed_at is null
order by a.created_at, a.id limit 1000;

-- name: AttachmentByID :many
select a.id::text as id, a.element_id::text as element_id, case when true then a.comment_id::text end as comment_id, case when true then a.author_id::text end as author_id, coalesce(m.display_name, 'Utente rimosso')::text as author_name, a.name, a.mime_type,
	a.size_bytes, a.sha256, a.width, a.height, a.created_at
from attachments a left join members m on m.tenant_id = a.tenant_id and m.id = a.author_id
where a.id = sqlc.arg(id)::uuid and a.removed_at is null
order by a.created_at, a.id limit 1000;

-- name: AttachmentsOfComment :many
select a.id::text as id, a.element_id::text as element_id, case when true then a.comment_id::text end as comment_id, case when true then a.author_id::text end as author_id, coalesce(m.display_name, 'Utente rimosso')::text as author_name, a.name, a.mime_type,
	a.size_bytes, a.sha256, a.width, a.height, a.created_at
from attachments a left join members m on m.tenant_id = a.tenant_id and m.id = a.author_id
where a.comment_id = sqlc.arg(comment_id)::uuid and a.removed_at is null
order by a.created_at, a.id limit 1000;

-- name: OwnCommentExists :one
select exists (select 1 from comments where id = sqlc.arg(id)::uuid and element_id = sqlc.arg(element_id)::uuid
	and author_id = sqlc.arg(author_id)::uuid and deleted_at is null)::boolean as found;

-- name: InsertAttachment :exec
insert into attachments (tenant_id, id, element_id, comment_id, author_id, name, mime_type, size_bytes, sha256, storage_key, width, height)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(element_id)::uuid, sqlc.narg(comment_id)::uuid, sqlc.arg(author_id)::uuid, sqlc.arg(name)::text, sqlc.arg(mime_type)::text,
	sqlc.arg(size_bytes)::bigint, sqlc.arg(sha256)::bytea, sqlc.arg(storage_key)::text, sqlc.narg(width), sqlc.narg(height));

-- name: RemoveAttachment :execrows
update attachments set removed_at = now() where id = sqlc.arg(id)::uuid and removed_at is null;

-- name: RemoveCommentAttachments :exec
update attachments set removed_at = now() where comment_id = sqlc.arg(comment_id)::uuid and removed_at is null;

-- name: LatestAttachmentID :one
select coalesce((select id::text from attachments where element_id = sqlc.arg(element_id)::uuid and removed_at is null order by created_at desc, id limit 1), '')::text as id;
