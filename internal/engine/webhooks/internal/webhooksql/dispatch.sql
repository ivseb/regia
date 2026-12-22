-- name: TenantRef :one
select id::text as id, slug, name from tenants where id = app_tenant();

-- name: MemberName :one
select display_name from members where id = $1;

-- name: TenantsWithOutbox :many
select distinct tenant_id::text from outbox_events where kind = 'webhook' and dispatched_at is null;

-- name: ClaimOutbox :many
update outbox_events o set dispatched_at = now()
where o.id in (select id from outbox_events where kind = 'webhook' and dispatched_at is null
               order by id limit 200 for update skip locked)
returning o.id, o.payload;

-- name: ActiveHooks :many
select id, events, filter from webhooks where active;

-- name: InsertDelivery :exec
insert into webhook_deliveries (tenant_id, id, webhook_id, event_id, event, body)
values (app_tenant(), $1, $2, $3, $4, $5);

-- name: CommentForEvent :one
select body_text, visibility_limited from comments where id = $1 and deleted_at is null;
