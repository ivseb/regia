-- name: ListDeadlines :many
select d.id, d.phase_key, p.label as phase_label, d.group_value, d.subgroup_value, d.due_on::text as due_on, d.note
from demand_campaign_deadlines d
join demand_campaign_phases p on p.tenant_id = d.tenant_id and p.campaign_id = d.campaign_id and p.key = d.phase_key
where d.campaign_id = $1
order by d.due_on, p.ordinal, coalesce(d.group_value, ''), coalesce(d.subgroup_value, '');

-- name: NextDeadline :one
select p.label as phase_label, d.due_on::text as due_on, d.group_value, d.note
from demand_campaign_deadlines d
join demand_campaign_phases p on p.tenant_id = d.tenant_id and p.campaign_id = d.campaign_id and p.key = d.phase_key
where d.campaign_id = sqlc.arg(campaign_id) and d.due_on >= sqlc.arg(today)::text::date and d.subgroup_value is null
  and (d.group_value is null or d.group_value = sqlc.narg(group_value)::text)
order by (d.group_value is null), d.due_on limit 1;

-- name: HasPhase :one
select exists (select 1 from demand_campaign_phases where campaign_id = $1 and key = $2);

-- name: FindDeadline :one
select id from demand_campaign_deadlines
where campaign_id = sqlc.arg(campaign_id) and phase_key = sqlc.arg(phase_key)
  and coalesce(group_value, '') = coalesce(sqlc.narg(group_value)::text, '')
  and coalesce(subgroup_value, '') = coalesce(sqlc.narg(subgroup_value)::text, '');

-- name: InsertDeadline :one
insert into demand_campaign_deadlines (tenant_id, campaign_id, phase_key, group_value, subgroup_value, due_on, note)
values (app_tenant(), sqlc.arg(campaign_id), sqlc.arg(phase_key), sqlc.narg(group_value),
        sqlc.narg(subgroup_value), sqlc.arg(due_on)::text::date, sqlc.arg(note))
returning id;

-- name: DeadlineDate :one
select due_on::text from demand_campaign_deadlines where id = $1;

-- name: UpdateDeadline :exec
update demand_campaign_deadlines set due_on = sqlc.arg(due_on)::text::date, note = sqlc.arg(note)
where id = sqlc.arg(id);

-- name: DeleteReminders :exec
delete from demand_campaign_reminders where deadline_id = $1;

-- name: DeleteDeadline :execrows
delete from demand_campaign_deadlines where id = $1 and campaign_id = $2;
