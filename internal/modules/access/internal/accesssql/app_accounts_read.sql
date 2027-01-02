-- name: ListAppAccounts :many
-- status: active, removed oppure all. signal: uno dei segnali scritti sulla riga, vuoto per tutti.
-- sort: name, last_login o removed; chi non ha quella data resta in fondo nei due versi.
select x.id, x.account_key, x.email, x.display_name, x.roles, x.privileged, x.last_login_at,
       x.member_id, m.display_name as member_name, coalesce(m.status, 'none')::text as member_status, x.status, x.first_seen_at, x.last_seen_at, x.removed_at,
       (select count(*) from access_review_items i where i.account_id = x.id and i.outcome = 'app_requested') as requested,
       count(*) over()::bigint as total
from app_accounts x left join members m on m.tenant_id = x.tenant_id and m.id = x.member_id
where x.application_id = sqlc.arg(app_id)::uuid and (sqlc.arg(status)::text = 'all' or x.status = sqlc.arg(status)::text)
  and (sqlc.arg(search)::text = '' or strpos(lower(concat_ws(' ', x.display_name, x.account_key, x.email, m.display_name, array_to_string(x.roles, ' '))), lower(sqlc.arg(search)::text)) > 0)
  and case sqlc.arg(signal)::text when '' then true when 'privileged' then x.privileged when 'suspended' then coalesce(m.status = 'suspended', false)
        when 'unmatched' then m.id is null when 'dormant' then coalesce(x.last_login_at < sqlc.narg(dormant_before)::timestamptz, false)
        when 'requested' then exists (select 1 from access_review_items i where i.account_id = x.id and i.outcome = 'app_requested') else false end
order by case when not sqlc.arg(descending)::bool then case sqlc.arg(sort)::text when 'last_login' then x.last_login_at when 'removed' then x.removed_at end end asc nulls last,
  case when sqlc.arg(descending)::bool then case sqlc.arg(sort)::text when 'last_login' then x.last_login_at when 'removed' then x.removed_at end end desc nulls last,
  case when sqlc.arg(descending)::bool and sqlc.arg(sort)::text = 'name' then lower(coalesce(nullif(x.display_name, ''), x.account_key)) end desc,
  lower(coalesce(nullif(x.display_name, ''), x.account_key)), x.id
limit sqlc.arg(row_limit)::bigint offset sqlc.arg(row_offset)::bigint;

-- name: ListAppImports :many
select i.id, i.source, i.mode, i.actor_member_id, m.display_name as actor_name, i.counts, i.created_at
from app_account_imports i left join members m on m.tenant_id = i.tenant_id and m.id = i.actor_member_id
where i.application_id = sqlc.arg(app_id)::uuid order by i.created_at desc limit 20;

-- name: ListAppAccountEvents :many
select ev.id, ev.account_key, ev.event, ev.roles, ev.actor_member_id, m.display_name as actor_name, ev.note, c.number as campaign_number, ev.created_at
from app_account_events ev
left join members m on m.tenant_id = ev.tenant_id and m.id = ev.actor_member_id
left join access_review_items i on i.tenant_id = ev.tenant_id and i.id = ev.item_id
left join access_campaigns c on c.tenant_id = i.tenant_id and c.id = i.campaign_id
where ev.application_id = sqlc.arg(app_id)::uuid order by ev.created_at desc, ev.id limit 2000;

-- name: AppAccountKey :one
select account_key from app_accounts where id = sqlc.narg(id)::uuid;

-- name: SnapshotAppAccounts :many
-- I conti attivi di un'applicazione, per fotografarli al lancio.
select x.id, x.account_key, x.email, x.display_name, x.roles, x.privileged, x.last_login_at, x.member_id, m.display_name as member_name, m.status as member_status
from app_accounts x left join members m on m.tenant_id = x.tenant_id and m.id = x.member_id
where x.application_id = sqlc.arg(app_id)::uuid and x.status = 'active'
order by lower(coalesce(nullif(x.display_name, ''), x.account_key));
