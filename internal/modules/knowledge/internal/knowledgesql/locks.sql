-- name: ActiveLock :one
select l.member_id::text as member_id, coalesce(m.display_name, '') as name, l.acquired_at, l.expires_at
from page_locks l left join members m on m.tenant_id = l.tenant_id and m.id = l.member_id
where l.element_id = sqlc.arg(page_id)::uuid and l.expires_at > now();

-- name: TakeLock :exec
insert into page_locks (tenant_id, element_id, member_id, expires_at, acquired_at)
values (app_tenant(), sqlc.arg(page_id)::uuid, sqlc.arg(member_id)::uuid, now() + make_interval(secs => sqlc.arg(ttl_seconds)::float8), now())
on conflict (tenant_id, element_id) do update set member_id = excluded.member_id, expires_at = excluded.expires_at,
	acquired_at = case when page_locks.member_id = excluded.member_id and page_locks.expires_at > now()
	                   then page_locks.acquired_at else now() end;

-- name: ReleaseLock :exec
delete from page_locks where element_id = sqlc.arg(page_id)::uuid and member_id::text = sqlc.arg(member_id);
