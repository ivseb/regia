-- name: ListInvites :many
select i.member_id, m.display_name, i.group_value,
       coalesce((select name from options where id::text = i.group_value),
                (select title from elements where id::text = i.group_value),
                i.group_value, '')::text as group_label,
       i.invited_at, i.reminded_at
from demand_campaign_invites i
join members m on m.tenant_id = i.tenant_id and m.id = i.member_id
where i.campaign_id = $1
order by m.display_name;

-- name: IsActiveMember :one
select exists (select 1 from members where id = $1 and status = 'active');

-- name: HasInvite :one
select exists (
    select 1 from demand_campaign_invites where campaign_id = $1 and member_id = $2
);

-- name: UpsertInvite :exec
insert into demand_campaign_invites (tenant_id, campaign_id, member_id, group_value, invited_by)
values (app_tenant(), $1, $2, $3, $4)
on conflict (tenant_id, campaign_id, member_id) do update set group_value = excluded.group_value;

-- name: DeleteInvite :execrows
delete from demand_campaign_invites where campaign_id = $1 and member_id = $2;

-- name: ListGroupChoices :many
select o.id as value, o.name as label
from field_defs f
join options o on o.tenant_id = f.tenant_id and o.option_set_id = f.option_set_id
where f.key = $1 and not o.archived
order by o.ordinal, o.name;

-- name: CurrentCampaign :one
select c.id, c.title, f.name as fiscal_year, c.group_field, c.hold_submissions
from demand_campaigns c
join fiscal_years f on f.tenant_id = c.tenant_id and f.id = c.fiscal_year_id
where c.status = 'open'
order by f.start_date desc limit 1;

-- name: InviteGroup :one
select group_value from demand_campaign_invites where campaign_id = $1 and member_id = $2;

-- name: ListYears :many
select f.id, f.name, f.start_date::text as start_date, f.end_date::text as end_date, f.envelope_cents, c.id as campaign_id
from fiscal_years f
left join demand_campaigns c on c.tenant_id = f.tenant_id and c.fiscal_year_id = f.id
order by f.start_date desc;

-- name: ListGroupFields :many
select distinct f.key, f.name, f.data_type
from type_fields tf
join field_defs f on f.tenant_id = tf.tenant_id and f.id = tf.field_id
join element_types t on t.tenant_id = tf.tenant_id and t.id = tf.type_id
where t.key = $1 and not f.is_multi and f.data_type in ('enum', 'string', 'element', 'member', 'group')
order by f.name;
