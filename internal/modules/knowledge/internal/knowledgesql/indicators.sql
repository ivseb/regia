-- name: ReviewCounts :one
select (count(*) filter (where k.next_review < current_date))::int as overdue,
       (count(*) filter (where k.next_review >= current_date and k.next_review <= current_date + 30))::int as soon
from kb_pages k join elements e on e.tenant_id = k.tenant_id and e.id = k.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
where k.controlled and k.next_review is not null and not e.is_draft and e.space_id = any(sqlc.arg(space_ids)::uuid[]);

-- name: ThreadCounts :one
select count(*)::int as open_threads, (count(*) filter (where t.orphan))::int as orphan_threads
from kb_threads t join elements e on e.tenant_id = t.tenant_id and e.id = t.page_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
where t.status = 'open' and e.space_id = any(sqlc.arg(space_ids)::uuid[])
  and exists (select 1 from kb_thread_comments c where c.thread_id = t.id and c.deleted_at is null);

-- name: OpenThreads :many
select t.id::text as thread_id, e.ref::text as key, e.title, s.key as space_key, t.quote, t.orphan,
       coalesce(l.body, '')::text as body, coalesce(m.display_name, '')::text as author, l.created_at,
       ((select count(*) from kb_thread_comments c where c.thread_id = t.id and c.deleted_at is null)::int - 1)::int as replies
from kb_threads t
join elements e on e.tenant_id = t.tenant_id and e.id = t.page_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join lateral (select c.body, c.author_id, c.created_at from kb_thread_comments c
              where c.thread_id = t.id and c.deleted_at is null order by c.created_at desc limit 1) l on true
left join members m on m.tenant_id = t.tenant_id and m.id = l.author_id
where t.status = 'open' and e.space_id = any(sqlc.arg(space_ids)::uuid[])
order by l.created_at desc limit sqlc.arg(max_rows);

-- name: CampaignCounts :one
select count(*)::int as active, (count(*) filter (where c.due_date < current_date))::int as overdue
from kb_read_campaigns c join elements e on e.tenant_id = c.tenant_id and e.id = c.page_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
where c.status = 'active' and e.space_id = any(sqlc.arg(space_ids)::uuid[]);

-- name: ReadingsMissing :one
select count(*)::int from kb_read_campaigns c
join elements e on e.tenant_id = c.tenant_id and e.id = c.page_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join kb_read_targets t on t.tenant_id = c.tenant_id and t.campaign_id = c.id
join members m on m.tenant_id = t.tenant_id and m.id = t.member_id and m.status = 'active'
where c.status = 'active' and e.space_id = any(sqlc.arg(space_ids)::uuid[])
  and not exists (select 1 from kb_read_confirms f where f.campaign_id = c.id and f.member_id = t.member_id and f.version >= c.version);

-- name: CampaignProgress :many
select e.ref::text as key, e.title, s.key as space_key, c.name, c.version, case when true then c.due_date::text end as due,
       (select count(*) from kb_read_targets t join members m on m.tenant_id = t.tenant_id and m.id = t.member_id and m.status = 'active' where t.campaign_id = c.id)::int as total,
       (select count(*) from kb_read_targets t join members m on m.tenant_id = t.tenant_id and m.id = t.member_id and m.status = 'active'
         where t.campaign_id = c.id and exists (select 1 from kb_read_confirms f where f.campaign_id = c.id and f.member_id = t.member_id and f.version >= c.version))::int as confirmed,
       coalesce(c.due_date < current_date, false)::bool as overdue
from kb_read_campaigns c
join elements e on e.tenant_id = c.tenant_id and e.id = c.page_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where c.status = 'active' and e.space_id = any(sqlc.arg(space_ids)::uuid[])
order by c.due_date nulls last, c.created_at limit sqlc.arg(max_rows);
