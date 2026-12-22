-- name: IsCampaignTarget :one
select exists (select 1 from kb_read_targets where campaign_id = sqlc.arg(campaign_id)::uuid and member_id = sqlc.arg(member_id)::uuid)::bool as present;

-- name: ConfirmReading :execrows
insert into kb_read_confirms (tenant_id, campaign_id, member_id, version) values (app_tenant(), sqlc.arg(campaign_id)::uuid, sqlc.arg(member_id)::uuid, sqlc.arg(version)::int)
on conflict do nothing;

-- name: PendingReaders :many
select t.member_id::text as member_id from kb_read_targets t
join members m on m.tenant_id = t.tenant_id and m.id = t.member_id and m.status = 'active'
where t.campaign_id = sqlc.arg(campaign_id)::uuid
  and not exists (select 1 from kb_read_confirms f where f.campaign_id = sqlc.arg(campaign_id)::uuid and f.member_id = t.member_id and f.version >= sqlc.arg(version)::int);

-- name: LastManualReminder :one
select manual_reminded_at from kb_read_campaigns where id = sqlc.arg(id)::uuid;

-- name: MarkManualReminder :exec
update kb_read_campaigns set manual_reminded_at = now() where id = sqlc.arg(id)::uuid;

-- name: ReadingExportRows :many
select m.display_name as name, coalesce(m.email, '')::text as email,
       case when true then (select max(f.confirmed_at) from kb_read_confirms f where f.campaign_id = sqlc.arg(campaign_id)::uuid and f.member_id = m.id and f.version = sqlc.arg(version)::int) end as confirmed_at,
       coalesce((select string_agg('v' || f.version || ' ' || to_char(f.confirmed_at at time zone 'UTC', 'YYYY-MM-DD HH24:MI') || ' UTC', '; ' order by f.version)
                 from kb_read_confirms f where f.campaign_id = sqlc.arg(campaign_id)::uuid and f.member_id = m.id and f.version <> sqlc.arg(version)::int), '')::text as others
from kb_read_targets t
join members m on m.tenant_id = t.tenant_id and m.id = t.member_id
where t.campaign_id = sqlc.arg(campaign_id)::uuid order by m.display_name;

-- name: ReopenCampaigns :many
update kb_read_campaigns set version = sqlc.arg(version)::int, status = 'active', closed_at = null, reminded_for = null, overdue_reminded_on = null,
       due_date = case when due_date is null then null else (current_date + renew_days) end
where page_id = sqlc.arg(page_id)::uuid and reopen_on_approval and version < sqlc.arg(version)::int
returning id::text as id, name, due_date;

-- name: MissingReadings :one
select count(distinct t.member_id)::int from kb_read_campaigns c
join kb_read_targets t on t.tenant_id = c.tenant_id and t.campaign_id = c.id
join members m on m.tenant_id = t.tenant_id and m.id = t.member_id and m.status = 'active'
where c.page_id = sqlc.arg(page_id)::uuid and c.status = 'active'
  and not exists (select 1 from kb_read_confirms x where x.campaign_id = c.id and x.member_id = t.member_id and x.version >= c.version);

-- name: DueCampaigns :many
select c.id::text as id, c.page_id::text as page_id, c.name, c.version, c.due_date::date as due_date, c.remind_days, c.reminded_for, c.overdue_reminded_on,
       coalesce(c.created_by::text, '')::text as creator, e.space_id::text as space_id, (c.due_date < current_date)::bool as late
from kb_read_campaigns c
join elements e on e.tenant_id = c.tenant_id and e.id = c.page_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
where c.status = 'active' and c.due_date is not null
  and c.due_date - c.remind_days <= current_date
for update of c skip locked;

-- name: MarkReminderSent :exec
update kb_read_campaigns set reminded_for = due_date where id = sqlc.arg(id)::uuid;

-- name: MarkOverdueReminded :exec
update kb_read_campaigns set overdue_reminded_on = current_date where id = sqlc.arg(id)::uuid;
