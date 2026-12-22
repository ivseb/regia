-- name: TenantsWithEmail :many
select distinct tenant_id::text from outbox_events
where dispatched_at is null and kind = $1 and coalesce(next_attempt_at, created_at) <= now();

-- name: ClaimEmailEvents :many
update outbox_events o set attempts = o.attempts + 1, next_attempt_at = now() + sqlc.arg(lease_seconds)::float8 * interval '1 second'
where o.id in (select id from outbox_events where dispatched_at is null and kind = sqlc.arg(kind)::text
	and coalesce(next_attempt_at, created_at) <= now() order by id limit 500 for update skip locked)
returning o.id, o.attempts, o.payload->>'notification_id' as notification_id;

-- name: EmailNotification :one
select n.id, n.kind, n.payload, n.element_id, coalesce(e.ref, '') as element_key, coalesce(e.title, '') as title,
       coalesce(t.key, '') as type_key, coalesce(a.display_name, '') as actor_name, n.read_at, n.created_at,
       n.member_id, coalesce(nullif(mb.email, ''), ac.email, '')::text as email, mb.display_name,
       coalesce(mb.locale, (select tl.locale from tenant_language tl), 'it')::text as locale
from notifications n
join members mb on mb.tenant_id = n.tenant_id and mb.id = n.member_id and mb.status = 'active'
left join accounts ac on ac.id = mb.account_id
left join elements e on e.tenant_id = n.tenant_id and e.id = n.element_id
left join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join members a on a.tenant_id = n.tenant_id and a.id = n.actor_id
where n.id::text = $1 and conf_can_see(e.confidential_root_id, n.member_id) and ((case when n.kind='program' then program_delivery_allowed(n.member_id,n.payload) else true end)
 and (n.element_id is null or program_notice_allowed(n.element_id,n.member_id))
 and (n.element_id is not null or not (n.payload ? 'element_id') or exists (select 1 from elements pe
 where pe.tenant_id=n.tenant_id and pe.id::text=n.payload->>'element_id' and conf_can_see(pe.confidential_root_id,n.member_id)
 and program_notice_allowed(pe.id,n.member_id))));

-- name: CloseEmailEvents :exec
update outbox_events set dispatched_at = now(), last_error = nullif(sqlc.arg(last_error)::text, '') where id = any(sqlc.arg(ids)::bigint[]);

-- name: MarkEmailed :exec
update notifications set emailed_at = now() where id::text = any($1::text[]);

-- name: RetryEmailEvents :exec
update outbox_events set next_attempt_at = now() + sqlc.arg(wait_seconds)::float8 * interval '1 second', last_error = sqlc.arg(last_error)::text
where id = any(sqlc.arg(ids)::bigint[]);
