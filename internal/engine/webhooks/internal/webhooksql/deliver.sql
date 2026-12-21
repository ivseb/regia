-- name: TenantsWithDueDeliveries :many
select distinct tenant_id::text from webhook_deliveries where status = 'pending' and next_attempt_at <= now();

-- name: ClaimDueDeliveries :many
update webhook_deliveries d set attempts = d.attempts + 1, last_attempt_at = now(),
  next_attempt_at = now() + sqlc.arg(lease_seconds)::float8 * interval '1 second'
from webhooks w
where w.tenant_id = d.tenant_id and w.id = d.webhook_id
  and d.id in (select id from webhook_deliveries where status = 'pending' and next_attempt_at <= now()
               order by next_attempt_at limit sqlc.arg(batch_size) for update skip locked)
returning d.id, d.webhook_id, d.event_id, d.event, d.body, d.attempts, w.url, w.secret_enc, w.active;

-- name: MarkDelivered :exec
update webhook_deliveries set status = 'delivered', response_status = sqlc.narg(response_status), last_error = null,
  duration_ms = sqlc.arg(duration_ms) where id = sqlc.arg(id);

-- name: MarkFailed :exec
update webhook_deliveries set status = 'failed', response_status = sqlc.narg(response_status), last_error = sqlc.arg(last_error),
  duration_ms = sqlc.arg(duration_ms) where id = sqlc.arg(id);

-- name: ScheduleRetry :exec
update webhook_deliveries set response_status = sqlc.narg(response_status), last_error = sqlc.arg(last_error), duration_ms = sqlc.arg(duration_ms),
  next_attempt_at = now() + sqlc.arg(wait_seconds)::float8 * interval '1 second' where id = sqlc.arg(id);
