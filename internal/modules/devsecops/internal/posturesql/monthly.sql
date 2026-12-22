-- name: Subscription :one
select query from security_report_subscriptions where member_id = sqlc.arg(member_id)::uuid;

-- name: Subscribe :exec
insert into security_report_subscriptions (member_id, query, sent_for) values (sqlc.arg(member_id)::uuid, sqlc.arg(query)::text, sqlc.arg(month)::date)
on conflict (tenant_id, member_id) do update set query = excluded.query;

-- name: Unsubscribe :exec
delete from security_report_subscriptions where member_id = sqlc.arg(member_id)::uuid;

-- name: SubscribedTenants :many
select distinct s.tenant_id::text as tenant_id from security_report_subscriptions s join tenants t on t.id = s.tenant_id where s.sent_for < sqlc.arg(month)::date;

-- name: TakeMonthlyReports :many
-- Segna come avvisate, in un colpo solo, le persone attive che aspettano il report del mese: due repliche non lo mandano due volte.
update security_report_subscriptions s set sent_for = sqlc.arg(month)::date
from members m
where m.tenant_id = s.tenant_id and m.id = s.member_id and m.status = 'active' and s.sent_for < sqlc.arg(month)::date
returning s.member_id::text as member_id, s.query;
