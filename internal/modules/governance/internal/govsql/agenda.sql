-- name: AutoAgendaBody :one
select auto_agenda, name from governance_bodies where id::text = sqlc.arg(body_id)::text and not archived;

-- name: NextOpenMeeting :one
select id::text, scheduled_at from meetings where body_id::text = sqlc.arg(body_id)::text and status in ('planned', 'convened')
and scheduled_at >= now() - interval '12 hours' order by scheduled_at, id limit 1;

-- name: ElementInOpenMeeting :one
select exists (select 1 from meeting_items i join meetings m on m.tenant_id = i.tenant_id and m.id = i.meeting_id
where i.element_id = sqlc.arg(element_id) and i.outcome is null and m.body_id::text = sqlc.arg(body_id)::text and m.status in ('planned', 'convened', 'held'));

-- name: AddAgendaItem :execrows
insert into meeting_items (tenant_id, meeting_id, element_id, ordinal, proposed, purpose)
values (app_tenant(), sqlc.arg(meeting_id), sqlc.arg(element_id), coalesce((select max(ordinal) from meeting_items where meeting_id = sqlc.arg(meeting_id)), 0) + 1, true, sqlc.arg(purpose))
on conflict (tenant_id, meeting_id, element_id) do nothing;

-- name: BodyComposeSettings :one
select auto_agenda, sample_size, ratify_offsession from governance_bodies where id::text = sqlc.arg(body_id)::text;

-- name: PreviousMeetingAt :one
select case when true then (select max(scheduled_at) from meetings where body_id::text = sqlc.arg(body_id)::text and id::text <> sqlc.arg(meeting_id)::text
and status <> 'cancelled' and scheduled_at < sqlc.arg(before)) end;

-- name: PostReviewOutcome :one
select i.outcome from meeting_items i join meetings m on m.tenant_id = i.tenant_id and m.id = i.meeting_id
where i.element_id::text = sqlc.arg(element_id)::text and i.purpose = 'retrospective_review' and m.status <> 'cancelled'
order by (i.outcome is null or i.outcome = 'deferred') desc, i.decided_at desc nulls last, m.scheduled_at desc limit 1;

-- name: MoveElementDates :exec
update elements set start_at = sqlc.arg(date), due_at = sqlc.arg(date) where id = sqlc.arg(id) and deleted_at is null;

-- name: HasOtherPendingAgendaItem :one
select exists (select 1 from meeting_items i join meetings m on m.tenant_id = i.tenant_id and m.id = i.meeting_id
where i.element_id::text = sqlc.arg(element_id)::text and i.outcome is null and m.body_id::text = sqlc.arg(body_id)::text and m.id::text <> sqlc.arg(meeting_id)::text and m.status in ('planned', 'convened'));
