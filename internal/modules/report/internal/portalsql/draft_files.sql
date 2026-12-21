-- name: DraftFilesOf :many
select draft_id::text as draft_id, id::text as id, name, mime_type, size_bytes, created_at from portal_draft_files
where draft_id = any(sqlc.arg(draft_ids)::uuid[]) order by created_at, id;

-- name: DraftUploadState :one
select true as found, (select count(*) from portal_draft_files f where f.draft_id = d.id) as files
from portal_drafts d where d.id = sqlc.arg(draft_id) and d.member_id = sqlc.arg(member_id);

-- name: AddDraftFile :one
insert into portal_draft_files (tenant_id, id, draft_id, member_id, name, mime_type, size_bytes, sha256, width, height)
values (app_tenant(), sqlc.arg(id), sqlc.arg(draft_id), sqlc.arg(member_id), sqlc.arg(name), sqlc.arg(mime_type), sqlc.arg(size_bytes),
  sqlc.arg(sha256), sqlc.narg(width), sqlc.narg(height))
returning id::text as id, name, mime_type, size_bytes, created_at;

-- name: TouchDraft :exec
update portal_drafts set updated_at = now() where id = $1;

-- name: RemoveDraftFile :execrows
delete from portal_draft_files where id = sqlc.arg(id) and draft_id = sqlc.arg(draft_id) and member_id = sqlc.arg(member_id);

-- name: DraftFilesToAttach :many
select name, mime_type, size_bytes, sha256, width, height from portal_draft_files where draft_id = $1 order by created_at, id;

-- name: AttachDraftFile :exec
insert into attachments (tenant_id, id, element_id, author_id, name, mime_type, size_bytes, sha256, storage_key, width, height)
values (app_tenant(), sqlc.arg(id), sqlc.arg(element_id), sqlc.arg(author_id), sqlc.arg(name), sqlc.arg(mime_type), sqlc.arg(size_bytes),
  sqlc.arg(sha256), sqlc.arg(storage_key), sqlc.narg(width), sqlc.narg(height));
