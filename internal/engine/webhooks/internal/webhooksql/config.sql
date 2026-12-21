-- name: ListWebhooks :many
select w.id, w.name, w.url, w.events, w.filter, w.active, w.secret_hint, w.created_at, w.updated_at,
  case when true then l.status end as last_status, case when true then l.at end as last_at,
  (select count(*) from webhook_deliveries d where d.webhook_id = w.id and d.status = 'failed' and d.created_at > now() - interval '24 hours') as failing,
  (select count(*) from webhook_deliveries d where d.webhook_id = w.id and d.status = 'pending') as pending
from webhooks w
left join lateral (select d.status, coalesce(d.last_attempt_at, d.created_at) as at from webhook_deliveries d
                   where d.webhook_id = w.id order by d.created_at desc limit 1) l on true
order by lower(w.name), w.created_at;

-- name: CountWebhooks :one
select count(*) from webhooks;

-- name: InsertWebhook :exec
insert into webhooks (tenant_id, id, name, url, secret_enc, secret_hint, events, filter, active, created_by)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9);

-- L'attivazione resta com'è quando non viene indicata (colonna mai nulla).
-- name: UpdateWebhook :execrows
update webhooks set name = sqlc.arg(name), url = sqlc.arg(url), events = sqlc.arg(events), filter = sqlc.arg(filter),
  updated_at = now(), active = coalesce(sqlc.narg(active)::boolean, active)
where id = sqlc.arg(id);

-- name: DeleteWebhook :execrows
delete from webhooks where id = $1;

-- name: RotateWebhookSecret :execrows
update webhooks set secret_enc = $2, secret_hint = $3, updated_at = now() where id = $1;

-- name: WebhookExists :one
select exists (select 1 from webhooks where id = $1);

-- name: ListDeliveries :many
select id, event_id, event, status, attempts, response_status, last_error, duration_ms,
  case when status = 'pending' then next_attempt_at end as next_attempt_at, last_attempt_at, created_at, redelivery_of, body
from webhook_deliveries where webhook_id = $1 order by created_at desc limit 100;

-- name: RedeliverDelivery :one
insert into webhook_deliveries (tenant_id, id, webhook_id, event_id, event, body, redelivery_of)
select tenant_id, sqlc.arg(id)::uuid, webhook_id, event_id, event, body, id from webhook_deliveries where id = sqlc.arg(source_id)::uuid
returning webhook_id;
