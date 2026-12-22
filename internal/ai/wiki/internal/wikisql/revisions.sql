-- name: PageHistory :many
select r.id::text as id, r.page_id::text as page_id, p.title as page_title, r.version, r.op, r.author, r.title, r.note, r.deleted, r.added, r.removed,
	r.restored_version, r.created_at, (r.version = p.version)::boolean as latest
from wiki_revisions r join wiki_pages p on p.id = r.page_id
where r.page_id = sqlc.arg(page_id) and p.member_id::text = sqlc.arg(member)::text order by r.version desc limit 500;

-- name: MemberLog :many
select r.id::text as id, r.page_id::text as page_id, p.title as page_title, r.version, r.op, r.author, r.title, r.note, r.deleted, r.added, r.removed,
	r.restored_version, r.created_at, (r.version = p.version)::boolean as latest
from wiki_revisions r join wiki_pages p on p.id = r.page_id
where r.member_id::text = sqlc.arg(member)::text order by r.created_at desc, r.version desc limit sqlc.arg(max_rows);

-- name: PageRevision :many
select r.id::text as id, r.page_id::text as page_id, p.title as page_title, r.version, r.op, r.author, r.title, r.note, r.deleted, r.added, r.removed,
	r.restored_version, r.created_at, (r.version = p.version)::boolean as latest
from wiki_revisions r join wiki_pages p on p.id = r.page_id
where r.page_id = sqlc.arg(page_id) and p.member_id::text = sqlc.arg(member)::text and r.version = sqlc.arg(version);

-- name: AddRevision :exec
insert into wiki_revisions (tenant_id, page_id, member_id, version, op, author, title, body, deleted, note, added, removed, restored_version)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);

-- name: RevisionSnapshot :one
select title, body, deleted from wiki_revisions where page_id = $1 and version = $2;

-- name: RevisionBody :one
select body, deleted from wiki_revisions where page_id = $1 and version = $2;

-- name: RevisionPage :one
select r.page_id::text as page_id, r.version, p.version as current_version
from wiki_revisions r join wiki_pages p on p.id = r.page_id
where r.id = $1;
