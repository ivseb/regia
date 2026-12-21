-- name: ListCandidates :many
select e.id, coalesce(e.ref, '') as ref, e.title, coalesce(o.name, '') as state, oc.title as campaign,
       case when jsonb_typeof(e.fields -> @group_field::text) = 'array'
            then nullif(e.fields -> @group_field::text ->> 0, '') else nullif(e.fields ->> @group_field::text, '') end as group_value
from ext_demand d
join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null and not e.is_draft
  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join demand_campaigns oc on oc.tenant_id = d.tenant_id and oc.id = d.campaign_id
left join budget_periods bp on bp.tenant_id = d.tenant_id and bp.id = d.budget_period_id
where d.campaign_id is distinct from @campaign_id::uuid and d.merged_into_element_id is null
  and coalesce(o.category, 'todo') in ('todo', 'in_progress')
  and (d.campaign_id is null or oc.status <> 'closed')
  and (bp.fiscal_year_id is null or bp.fiscal_year_id = @fiscal_year_id::uuid)
order by e.created_at desc, e.id limit 500;

-- name: AddRequests :execrows
update ext_demand set campaign_id = @campaign_id::uuid
where element_id = any(@element_ids::uuid[]) and campaign_id is distinct from @campaign_id::uuid;

-- name: RemoveRequest :execrows
update ext_demand set campaign_id = null where element_id = @element_id and campaign_id = @campaign_id::uuid;

-- name: LatestOpenCampaign :one
select c.id, c.group_field from demand_campaigns c
join fiscal_years f on f.tenant_id = c.tenant_id and f.id = c.fiscal_year_id
where c.status = 'open' order by f.start_date desc limit 1;

-- name: InvitedGroup :one
select i.group_value from demand_campaign_invites i
where i.campaign_id = $1 and i.member_id = $2 and i.group_value is not null;

-- name: AppliesToType :one
select exists (
    select 1 from type_fields tf
    join field_defs f on f.tenant_id = tf.tenant_id and f.id = tf.field_id
    join element_types t on t.tenant_id = tf.tenant_id and t.id = tf.type_id
    where t.key = @type_key and f.key = @field_key and not f.is_multi
);

-- name: AttachRequest :exec
update ext_demand set campaign_id = @campaign_id::uuid where element_id = @element_id and campaign_id is null;

-- name: MeetingHasRequest :one
select exists (select 1 from meeting_items where meeting_id = @meeting_id and element_id = @element_id::uuid);
