-- name: ReadablePage :one
select p.id::text as id, p.title, p.body, p.version, p.updated_by, p.shared, coalesce(p.promoted_key, '')::text as promoted_key,
	(p.deleted_at is not null)::boolean as deleted, p.created_at, p.updated_at, (p.member_id::text = sqlc.arg(member)::text)::boolean as mine, coalesce(m.display_name, '')::text as owner
from wiki_pages p left join members m on m.id = p.member_id
where p.id = sqlc.arg(id) and (p.member_id::text = sqlc.arg(member)::text or (p.deleted_at is null and (p.shared or exists (select 1 from wiki_shares s where s.page_id = p.id and (s.member_id::text = sqlc.arg(member)::text
	or s.group_id in (select g.group_id from group_members g where g.member_id::text = sqlc.arg(member)::text
		and (g.expires_at is null or g.expires_at > now())))))));

-- name: LockPage :one
select p.id::text as id, p.title, p.body, p.version, p.updated_by, p.shared, coalesce(p.promoted_key, '')::text as promoted_key,
	(p.deleted_at is not null)::boolean as deleted, p.created_at, p.updated_at, (p.member_id::text = sqlc.arg(member)::text)::boolean as mine, coalesce(m.display_name, '')::text as owner
from wiki_pages p left join members m on m.id = p.member_id
where p.id = sqlc.arg(id) for update of p;

-- name: PageByTitle :one
select p.id::text as id, p.title, p.body, p.version, p.updated_by, p.shared, coalesce(p.promoted_key, '')::text as promoted_key,
	(p.deleted_at is not null)::boolean as deleted, p.created_at, p.updated_at, (p.member_id::text = sqlc.arg(member)::text)::boolean as mine, coalesce(m.display_name, '')::text as owner
from wiki_pages p left join members m on m.id = p.member_id
where p.member_id::text = sqlc.arg(member)::text and lower(p.title) = lower(sqlc.arg(title)::text) and p.deleted_at is null;

-- name: MemberPages :many
select p.id::text as id, p.title, p.body, p.version, p.updated_by, p.shared, coalesce(p.promoted_key, '')::text as promoted_key,
	(p.deleted_at is not null)::boolean as deleted, p.created_at, p.updated_at, (p.member_id::text = sqlc.arg(member)::text)::boolean as mine, coalesce(m.display_name, '')::text as owner
from wiki_pages p left join members m on m.id = p.member_id
where p.member_id::text = sqlc.arg(member)::text and p.deleted_at is null order by p.updated_at desc limit sqlc.arg(max_rows);

-- name: PagesSharedWithMember :many
select p.id::text as id, p.title, p.body, p.version, p.updated_by, p.shared, coalesce(p.promoted_key, '')::text as promoted_key,
	(p.deleted_at is not null)::boolean as deleted, p.created_at, p.updated_at, (p.member_id::text = sqlc.arg(member)::text)::boolean as mine, coalesce(m.display_name, '')::text as owner
from wiki_pages p left join members m on m.id = p.member_id
where p.member_id::text <> sqlc.arg(member)::text and p.deleted_at is null and (p.shared or exists (select 1 from wiki_shares s where s.page_id = p.id and (s.member_id::text = sqlc.arg(member)::text
	or s.group_id in (select g.group_id from group_members g where g.member_id::text = sqlc.arg(member)::text
		and (g.expires_at is null or g.expires_at > now())))))
order by p.updated_at desc limit 100;

-- name: PageAudience :many
select page_id::text as page_id, count(*)::int8 as audience from wiki_shares where owner_id::text = $1 group by page_id;

-- name: CountMemberPages :one
select count(*) from wiki_pages where member_id::text = $1 and deleted_at is null;

-- name: TitleTaken :one
select exists (select 1 from wiki_pages where member_id::text = sqlc.arg(member)::text and lower(title) = lower(sqlc.arg(title)::text)
	and deleted_at is null and id::text <> sqlc.arg(excluded_id)::text);

-- name: InsertPage :one
insert into wiki_pages (tenant_id, member_id, title, body, updated_by)
values (app_tenant(), $1, $2, $3, $4) returning id::text as id;

-- name: WritePage :exec
update wiki_pages set title = sqlc.arg(title), body = sqlc.arg(body), version = sqlc.arg(version), updated_by = sqlc.arg(updated_by), updated_at = now(),
	deleted_at = case when sqlc.arg(deleted)::boolean then coalesce(deleted_at, now()) else null end where id = sqlc.arg(id);

-- name: SetPageShared :exec
update wiki_pages set shared = $2 where id = $1;

-- name: SetPagePromoted :exec
update wiki_pages set promoted_key = $3 where id = $1 and member_id::text = $2;
