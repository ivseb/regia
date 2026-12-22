-- name: ListTenants :many
select id from tenants;

-- name: InsertReminder :one
insert into demand_campaign_reminders (tenant_id, deadline_id, days_before, recipients)
values (app_tenant(), $1, $2, $3)
on conflict do nothing returning true;

-- name: MarkReminded :exec
update demand_campaign_invites set reminded_at = now()
where campaign_id = sqlc.arg(campaign_id) and member_id = any(sqlc.arg(members)::uuid[]);

-- name: ReminderRecipients :many
select member_id::text from demand_campaign_invites
where campaign_id = sqlc.arg(campaign_id)
  and (sqlc.narg(group_value)::text is null or group_value = sqlc.narg(group_value)::text)
union
select gm.member_id::text from groups g, lateral group_effective_members(g.id) gm(member_id)
where g.name = sqlc.arg(group_name)
union
select created_by::text from demand_campaigns where id = sqlc.arg(campaign_id) and created_by is not null;
