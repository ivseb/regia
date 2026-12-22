-- name: AddSource :exec
insert into wiki_sources (tenant_id, member_id, kind, element_id, page_id, text, note)
values (app_tenant(), $1, $2, $3, $4, $5, $6);

-- name: PendingSources :many
select id::text as id, kind, coalesce(element_id::text, '')::text as element_id, coalesce(page_id::text, '')::text as page_id, text, note, created_at
from wiki_sources where member_id::text = $1 and used_at is null order by created_at limit 20;

-- name: MarkSourcesUsed :exec
update wiki_sources set used_at = now() where member_id::text = sqlc.arg(member)::text and id::text = any(sqlc.arg(ids)::text[]);

-- name: WikiState :one
select auto, coalesce(running_until > now(), false)::boolean as running, requested_at, last_run_at, last_outcome, last_error,
	last_pages, last_note from wiki_state where member_id::text = $1;

-- name: SetAutoUpdate :exec
insert into wiki_state (tenant_id, member_id, auto) values (app_tenant(), $1, $2)
on conflict (tenant_id, member_id) do update set auto = excluded.auto, updated_at = now();

-- name: ClaimUpdate :execrows
insert into wiki_state (tenant_id, member_id, running_until) values (app_tenant(), sqlc.arg(member_id), now() + sqlc.arg(ttl)::text::interval)
on conflict (tenant_id, member_id) do update set running_until = excluded.running_until, updated_at = now()
where wiki_state.running_until is null or wiki_state.running_until < now();

-- name: RequestUpdate :exec
insert into wiki_state (tenant_id, member_id, requested_at) values (app_tenant(), $1, now())
on conflict (tenant_id, member_id) do update set requested_at = now(), updated_at = now();

-- name: FinishUpdate :exec
update wiki_state set running_until = null, requested_at = null, last_run_at = now(), last_outcome = sqlc.arg(outcome),
	last_error = sqlc.narg(error), last_pages = sqlc.arg(pages), last_note = sqlc.arg(note), updated_at = now() where member_id::text = sqlc.arg(member)::text;

-- name: PurgeDeletedPages :execrows
delete from wiki_pages where member_id::text = sqlc.arg(member)::text and deleted_at < now() - make_interval(days => sqlc.arg(days)::int);

-- name: PurgeOldRevisions :execrows
delete from wiki_revisions r using wiki_pages p where p.id = r.page_id and r.member_id::text = sqlc.arg(member)::text
	and r.created_at < now() - make_interval(days => sqlc.arg(days)::int) and r.version < p.version;

-- name: PurgeUsedSources :execrows
delete from wiki_sources where member_id::text = sqlc.arg(member)::text and used_at < now() - make_interval(days => sqlc.arg(days)::int);
