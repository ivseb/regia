-- name: SubmitReview :exec
update ext_review set stage = $2, submitted_at = now(), due_on = sqlc.arg(due_on)::date where element_id = $1;

-- name: PauseReviewStage :exec
update ext_review set stage = sqlc.arg(stage)::text,
  paused_on = case when due_on is not null and stage in ('submitted','exam') then sqlc.arg(today)::date else paused_on end
where element_id = $1;

-- name: CancelReview :exec
update ext_review set stage = 'cancelled' where element_id = $1;

-- name: ResumeReviewShifted :exec
update ext_review set stage = sqlc.arg(stage)::text, paused_on = null, due_on = sqlc.arg(due_on)::date,
  reminded_at = case when sqlc.arg(restart_alerts)::bool then null else reminded_at end,
  overdue_notified_at = case when sqlc.arg(restart_alerts)::bool then null else overdue_notified_at end
where element_id = $1;

-- name: ResumeReview :exec
update ext_review set stage = $2, paused_on = null where element_id = $1;

-- name: ConcludeReview :exec
update ext_review set stage = 'concluded', outcome = $2, outcome_label = $3, outcome_polarity = $4,
  decision_note = $5, decided_at = now(), decided_by = $6 where element_id = $1;

-- name: SLATenants :many
select distinct tenant_id::text from ext_review
where stage in ('submitted','exam') and due_on is not null and escalated_at is null;

-- name: MarkReminded :exec
update ext_review set reminded_at = now() where element_id = $1;

-- name: MarkOverdueNotified :exec
update ext_review set overdue_notified_at = now(), reminded_at = coalesce(reminded_at, now()) where element_id = $1;

-- name: MarkEscalated :exec
update ext_review set escalated_at = now() where element_id = $1;

-- name: TouchElement :exec
update elements set version = version + 1, updated_by = $2 where id = $1;
