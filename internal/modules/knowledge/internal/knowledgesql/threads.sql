-- name: ListThreads :many
select t.id::text as id, t.quote, t.prefix, t.suffix, t.pos, t.nth, t.orphan, t.status, t.anchored_version,
       coalesce(r.display_name, '')::text as resolved_by, t.resolved_at, coalesce(c.display_name, '')::text as created_by, t.created_at
from kb_threads t
left join members c on c.tenant_id = t.tenant_id and c.id = t.created_by
left join members r on r.tenant_id = t.tenant_id and r.id = t.resolved_by
where t.page_id = sqlc.arg(page_id)::uuid
order by (t.status = 'open') desc, t.created_at desc
limit sqlc.arg(max_rows);

-- name: ListThreadComments :many
select c.id::text as id, c.thread_id::text as thread_id, c.author_id as author_id, coalesce(m.display_name, 'Utente rimosso')::text as author, c.body, c.mentions, c.created_at, c.edited_at
from kb_thread_comments c
join kb_threads t on t.tenant_id = c.tenant_id and t.id = c.thread_id
left join members m on m.tenant_id = c.tenant_id and m.id = c.author_id
where t.page_id = sqlc.arg(page_id)::uuid and c.deleted_at is null
order by c.created_at, c.id;

-- name: CountThreads :one
select count(*) from kb_threads where page_id = sqlc.arg(page_id)::uuid;

-- name: PageBody :one
select body from elements where id = sqlc.arg(id)::uuid;

-- name: InsertThread :exec
insert into kb_threads (tenant_id, id, page_id, quote, prefix, suffix, pos, nth, anchored_version, created_by)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(page_id)::uuid, sqlc.arg(quote)::text, sqlc.arg(prefix)::text, sqlc.arg(suffix)::text,
  sqlc.narg(pos)::int, sqlc.arg(nth)::int, sqlc.arg(anchored_version)::int, sqlc.narg(created_by)::uuid);

-- name: InsertThreadComment :exec
insert into kb_thread_comments (tenant_id, id, thread_id, author_id, body, mentions)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(thread_id)::uuid, sqlc.narg(author_id)::uuid, sqlc.arg(body)::text, sqlc.arg(mentions)::jsonb);

-- name: LockThread :one
select id::text as id, page_id::text as page_id, quote, status, coalesce(created_by::text, '')::text as created_by
from kb_threads where id = sqlc.arg(id)::uuid for update;

-- name: ThreadAuthors :many
select distinct author_id::text as author_id from kb_thread_comments where thread_id = sqlc.arg(thread_id)::uuid and deleted_at is null and author_id is not null;

-- name: ReopenThread :exec
update kb_threads set status = 'open', resolved_by = null, resolved_at = null where id = sqlc.arg(id)::uuid;

-- name: ResolveThread :exec
update kb_threads set status = 'resolved', resolved_by = sqlc.narg(resolved_by)::uuid, resolved_at = now() where id = sqlc.arg(id)::uuid;

-- name: LockThreadComment :one
select coalesce(author_id::text, '')::text as author_id from kb_thread_comments
where id = sqlc.arg(id)::uuid and thread_id = sqlc.arg(thread_id)::uuid and deleted_at is null for update;

-- name: DeleteThreadComment :exec
update kb_thread_comments set deleted_at = now() where id = sqlc.arg(id)::uuid;

-- name: AnchoredThreads :many
select id::text as id, quote, prefix, suffix, pos, nth, orphan from kb_threads where page_id = sqlc.arg(page_id)::uuid and pos is not null;

-- name: MarkThreadOrphan :exec
update kb_threads set orphan = true where id = sqlc.arg(id)::uuid;

-- name: ReanchorThread :exec
update kb_threads set orphan = false, pos = sqlc.arg(pos)::int, nth = sqlc.arg(nth)::int, prefix = sqlc.arg(prefix)::text, suffix = sqlc.arg(suffix)::text,
	anchored_version = sqlc.arg(anchored_version)::int
where id = sqlc.arg(id)::uuid;
