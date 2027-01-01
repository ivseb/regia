-- name: ListCampaignRequests :many
select e.id, coalesce(e.ref, '') as ref, e.title, coalesce(o.name, '') as state,
       d.is_mandatory, d.score, d.estimate_low_cents, d.estimate_high_cents,
       (d.estimate_verified_at is not null and d.estimate_verified_low_cents is not distinct from d.estimate_low_cents
        and d.estimate_verified_high_cents is not distinct from d.estimate_high_cents)::boolean as verified,
       coalesce((select m.display_name from members m where m.tenant_id = d.tenant_id and m.id = d.estimate_verified_by), '')::text as verified_by, coalesce(d.estimate_verified_by::text, '')::text as verifier_id,
       coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budgets b
                 join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
                 where b.element_id = e.id and b.fiscal_year_id = @fiscal_year_id
                 and b.status = 'approved' and b.kind <> 'forecast'), 0)::bigint as approved,
       coalesce(w.status, '')::text as budget_status, coalesce(w.cents, 0)::bigint as budget_cents, coalesce(w.later_cents, 0)::bigint as later_cents,
       coalesce((select u.name from org_units u where u.tenant_id = d.tenant_id and u.id = d.requesting_unit_id), '')::text as requesting_unit,
       w.allocation_id, w.fund_id, coalesce(w.payer, '')::text as payer,
       case when jsonb_typeof(e.fields -> @group_field::text) = 'array'
            then nullif(e.fields -> @group_field::text ->> 0, '') else nullif(e.fields ->> @group_field::text, '') end as group_value,
       case when jsonb_typeof(e.fields -> @subgroup_field::text) = 'array'
            then nullif(e.fields -> @subgroup_field::text ->> 0, '') else nullif(e.fields ->> @subgroup_field::text, '') end as subgroup_value
from ext_demand d
join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null and not e.is_draft
  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join lateral (
  select b.status, b.allocation_id, p.fund_id, p.name as payer,
    (select sum(l.amount_cents) from budget_lines l where l.tenant_id = b.tenant_id and l.budget_id = b.id) as cents,
    (select sum(y.amount_cents) from budget_lines l join budget_line_years y on y.tenant_id = l.tenant_id and y.line_id = l.id
      where l.tenant_id = b.tenant_id and l.budget_id = b.id) as later_cents
  from budgets b left join lateral budget_payer(b.allocation_id) p on true
  where b.tenant_id = e.tenant_id and b.element_id = e.id and b.fiscal_year_id = @fiscal_year_id and b.kind <> 'forecast' and b.status in ('approved', 'submitted', 'draft')
  order by array_position(array['approved', 'submitted', 'draft'], b.status) limit 1
) w on true
where d.campaign_id = @campaign_id::uuid and d.merged_into_element_id is null and coalesce(o.category, 'todo') in ('todo', 'in_progress')
order by e.created_at, e.id;

-- name: GroupLabels :many
select v::text as value, coalesce((select name from options where id::text = v),
       (select title from elements where id::text = v and deleted_at is null), v)::text as label
from unnest(sqlc.arg(group_values)::text[]) v;

-- name: GroupOption :one
select o.id from field_defs f join options o on o.tenant_id = f.tenant_id and o.option_set_id = f.option_set_id
where f.key = @field_key and (o.id::text = @value::text or lower(o.name) = lower(@value::text))
order by (o.id::text = @value::text) desc, o.archived limit 1;
