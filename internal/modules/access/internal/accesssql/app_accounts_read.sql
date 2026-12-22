-- name: ListAppAccounts :many
-- status: active, removed oppure all.
select x.id, x.account_key, x.email, x.display_name, x.roles, x.privileged, x.last_login_at,
       x.member_id, m.display_name as member_name, coalesce(m.status, 'none')::text as member_status, x.status, x.first_seen_at, x.last_seen_at, x.removed_at,
       (select count(*) from access_review_items i where i.account_id = x.id and i.outcome = 'app_requested') as requested
from app_accounts x left join members m on m.tenant_id = x.tenant_id and m.id = x.member_id
where x.application_id = sqlc.arg(app_id)::uuid and (sqlc.arg(status)::text = 'all' or x.status = sqlc.arg(status)::text)
order by lower(coalesce(nullif(x.display_name, ''), x.account_key)) limit 50000;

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
