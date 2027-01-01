-- name: InsertMeeting :exec
insert into meetings (tenant_id, id, body_id, scheduled_at, status, title, location, link, created_by, duration_minutes, capacity, series_id)
values (app_tenant(), sqlc.arg(id), sqlc.arg(body_id), sqlc.arg(scheduled_at), 'planned', sqlc.arg(title), sqlc.arg(location), sqlc.arg(link), sqlc.narg(created_by)::uuid,
    sqlc.narg(duration_minutes), sqlc.narg(capacity), sqlc.narg(series_id)::uuid);

-- name: UpdateMeeting :exec
update meetings set scheduled_at = sqlc.arg(scheduled_at), title = sqlc.arg(title), location = sqlc.arg(location), link = sqlc.arg(link) where id = sqlc.arg(id);

-- name: SetMeetingStatus :exec
update meetings set status = sqlc.arg(status)::text,
    convened_at = case when sqlc.arg(status)::text = 'convened' then now() else convened_at end,
    held_at = case when sqlc.arg(status)::text = 'held' then now() else held_at end,
    cancel_reason = case when sqlc.arg(status)::text = 'cancelled' then sqlc.narg(reason)::text else cancel_reason end,
    cancelled_at = case when sqlc.arg(status)::text = 'cancelled' then now() else cancelled_at end,
    cancelled_by = case when sqlc.arg(status)::text = 'cancelled' then sqlc.narg(cancelled_by)::uuid else cancelled_by end
where id = sqlc.arg(id);

-- name: MarkPresent :exec
update meeting_attendance set present = true where meeting_id = sqlc.arg(meeting_id) and member_id = sqlc.arg(member_id) and not present;

-- name: RefreshAttendance :exec
insert into meeting_attendance (tenant_id, meeting_id, member_id, voting, present)
select app_tenant(), sqlc.arg(meeting_id), e.member_id, e.voting, false from body_effective_members(sqlc.arg(body_id)) e
join members m on m.id = e.member_id and m.status = 'active'
on conflict (tenant_id, meeting_id, member_id) do update set voting = excluded.voting;

-- name: PruneAttendance :exec
delete from meeting_attendance a where a.meeting_id = sqlc.arg(meeting_id) and not a.present
and a.member_id not in (select e.member_id from body_effective_members(sqlc.arg(body_id)) e);

-- name: AddItem :exec
insert into meeting_items (tenant_id, meeting_id, element_id, ordinal, proposed, purpose)
values (app_tenant(), sqlc.arg(meeting_id), sqlc.arg(element_id), coalesce((select max(ordinal) from meeting_items where meeting_id = sqlc.arg(meeting_id)), 0) + 1, sqlc.arg(proposed), sqlc.arg(purpose));

-- name: RemoveUndecidedItem :execrows
delete from meeting_items where meeting_id = sqlc.arg(meeting_id) and element_id = sqlc.arg(element_id) and outcome is null;

-- name: SetPresence :execrows
update meeting_attendance set present = sqlc.arg(present) where meeting_id = sqlc.arg(meeting_id) and member_id::text = sqlc.arg(member_id)::text;

-- name: LockItem :one
select (outcome is not null)::bool as decided, purpose from meeting_items where meeting_id = sqlc.arg(meeting_id) and element_id = sqlc.arg(element_id) for update;

-- name: SaveMinutesText :exec
-- La data delle decisioni è quella della bozza da cui nasce il testo: ritoccare una bozza salvata non la sposta.
update meetings set minutes_text = sqlc.narg(text),
    minutes_based_at = case when sqlc.narg(based_at)::pg_catalog.timestamptz is not null then least(sqlc.narg(based_at)::pg_catalog.timestamptz, now())
        when minutes_text is null then now() else minutes_based_at end
where id = sqlc.arg(id);

-- name: ApproveMinutesText :exec
update meetings set status = 'minuted', minutes_text = sqlc.arg(text)::text, minutes_hash = sqlc.arg(hash)::text,
minutes_approved_at = now(), minutes_approved_by = sqlc.arg(approved_by)::uuid where id = sqlc.arg(id);
