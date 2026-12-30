-- name: PushSetting :one
select coalesce((select enabled from tenant_push), false)::boolean as enabled,
       (select count(*) from push_devices d join members m on m.tenant_id = d.tenant_id and m.id = d.member_id and m.status = 'active') as devices,
       (select count(distinct d.member_id) from push_devices d join members m on m.tenant_id = d.tenant_id and m.id = d.member_id and m.status = 'active') as people;

-- name: SetPushSetting :exec
insert into tenant_push (enabled, updated_by) values (sqlc.arg(enabled), sqlc.arg(member_id)::uuid)
on conflict (tenant_id) do update set enabled = excluded.enabled, updated_by = excluded.updated_by, updated_at = now();

-- name: ListDevices :many
select id::text as id, endpoint, p256dh, auth, label, created_at, last_sent_at, coalesce(last_error, '')::text as last_error
from push_devices where member_id = sqlc.arg(member_id) order by created_at, id;

-- name: SaveDevice :one
insert into push_devices (member_id, endpoint, p256dh, auth, label)
values (sqlc.arg(member_id), sqlc.arg(endpoint), sqlc.arg(p256dh), sqlc.arg(auth), sqlc.arg(label))
on conflict (tenant_id, endpoint) do update set member_id = excluded.member_id, p256dh = excluded.p256dh, auth = excluded.auth,
	label = excluded.label, last_error = null,
	created_at = case when push_devices.member_id = excluded.member_id then push_devices.created_at else now() end
returning id::text;

-- name: TrimDevices :exec
delete from push_devices where member_id = sqlc.arg(member_id)::uuid and id not in (
	select d.id from push_devices d where d.member_id = sqlc.arg(member_id)::uuid order by coalesce(d.last_sent_at, d.created_at) desc, d.id limit sqlc.arg(keep)::int);

-- name: DeleteDevice :execrows
delete from push_devices where member_id = sqlc.arg(member_id) and id::text = sqlc.arg(id)::text;

-- name: DropDevice :exec
delete from push_devices where id::text = sqlc.arg(id)::text;

-- name: DeviceSent :exec
update push_devices set last_sent_at = now(), last_error = null where id::text = sqlc.arg(id)::text;

-- name: DeviceFailed :exec
update push_devices set last_error = sqlc.arg(last_error)::text where id::text = sqlc.arg(id)::text;

-- name: RecentUnread :many
select id::text from notifications
where member_id = sqlc.arg(member_id) and read_at is null and created_at > now() - sqlc.arg(window_seconds)::float8 * interval '1 second'
order by created_at desc, id desc limit 20;
