-- name: MemberSchedules :one
select exists (select 1 from governance_bodies b join body_effective_members(b.id) e on true
  where b.id = sqlc.arg(body_id) and b.calendar_by = 'members' and e.member_id::text = sqlc.arg(member_id)::text)::bool as can;

-- name: SeriesMeetings :many
select s.id::text as id from meetings m join meetings s on s.tenant_id = m.tenant_id and s.series_id = m.series_id
where m.id = sqlc.arg(meeting_id) and s.status in ('planned', 'convened') and (s.scheduled_at > now() or s.id = m.id)
order by s.scheduled_at, s.id limit 200;

-- name: SessionClash :one
select exists (select 1 from meetings where body_id = sqlc.arg(body_id) and scheduled_at = sqlc.arg(at) and status <> 'cancelled'
  and id::text <> all(sqlc.arg(except_ids)::text[]))::bool as clash;

-- name: SetMeetingSlot :exec
update meetings set duration_minutes = coalesce(sqlc.narg(duration_minutes), duration_minutes),
    capacity = case when sqlc.arg(set_capacity)::bool then sqlc.narg(capacity) else capacity end
where id = sqlc.arg(id);

-- name: SaveCalendarFeed :exec
insert into calendar_feeds (tenant_id, member_id, token_hash) values (app_tenant(), sqlc.arg(member_id), sqlc.arg(token_hash))
on conflict (tenant_id, member_id) do update set token_hash = excluded.token_hash, created_at = now(), last_used_at = null;

-- name: DeleteCalendarFeed :execrows
delete from calendar_feeds where member_id = sqlc.arg(member_id);

-- name: CalendarFeedOf :one
select created_at, last_used_at from calendar_feeds where member_id = sqlc.arg(member_id);

-- name: UseCalendarFeed :one
select tenant_id::text as tenant_id, member_id::text as member_id from calendar_feed_use(sqlc.arg(token_hash)::bytea);

-- name: FeedMeetings :many
select m.id::text as id, b.name as body, m.title, m.scheduled_at, m.duration_minutes, m.location, m.link, m.status, m.created_at
from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id and not b.archived
where m.scheduled_at > now() - interval '90 days'
  and (b.chair_id::text = sqlc.arg(member_id)::text or b.secretary_id::text = sqlc.arg(member_id)::text
       or exists (select 1 from body_effective_members(b.id) e where e.member_id::text = sqlc.arg(member_id)::text))
order by m.scheduled_at, m.id limit 1000;

-- Chi viene avvisato di una seduta nuova: chi siede nell'organo oggi, senza chi agisce.
-- name: CountBodyPeople :one
select count(distinct x.member_id)::int from (
    select e.member_id from body_effective_members(sqlc.arg(body_id)) e
    union select b.chair_id from governance_bodies b where b.id = sqlc.arg(body_id)
    union select b.secretary_id from governance_bodies b where b.id = sqlc.arg(body_id)
  ) x join members p on p.id = x.member_id and p.status = 'active'
  where x.member_id::text <> sqlc.arg(actor_id)::text;
