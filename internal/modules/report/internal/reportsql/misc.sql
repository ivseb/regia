-- name: LatestStatusReportID :one
select coalesce((select id::text from status_reports where element_id = $1 order by period_end desc, id limit 1), '')::text;

-- name: MarkGuidedDraftPublished :exec
update guided_drafts set published_id = sqlc.arg(published_id)::uuid, portal_id = null,
    revision = revision + 1, updated_at = now() where portal_id = sqlc.arg(portal_id)::uuid and owner_id = sqlc.arg(owner_id)::uuid;

-- name: ReviewTypeChoices :many
select key, name from review_types where not archived order by name;

-- name: FieldChoices :many
select key, name from field_defs where data_type in ('enum', 'state', 'string', 'boolean') and not is_multi order by name;

-- name: RecentUpdateRequest :one
select exists (select 1 from notifications where element_id = sqlc.arg(element_id)::uuid and actor_id = sqlc.arg(actor_id)::uuid and kind = sqlc.arg(kind)::text
    and payload->>'event' = 'update_requested' and created_at > now() - interval '1 hour');
