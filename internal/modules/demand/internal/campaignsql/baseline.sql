-- name: CloseCampaign :exec
update demand_campaigns
set status = 'closed', closed_at = now(), closed_by = sqlc.narg(closed_by),
    baseline_id = @baseline_id::uuid, updated_at = now()
where id = @id;

-- name: CreateBaseline :one
insert into portfolio_baselines (tenant_id, campaign_id, fiscal_year_id, taken_by, envelope_cents, total_cents, inside_cents, note)
values (app_tenant(), @campaign_id, @fiscal_year_id, sqlc.narg(taken_by), sqlc.narg(envelope_cents), @total_cents, @inside_cents, @note)
returning id;

-- name: AddBaselineItem :exec
insert into portfolio_baseline_items (
    tenant_id, baseline_id, element_id, rank, ref, title, group_value, subgroup_value,
    score, amount_cents, amount_source, inside, state, asked_cents, later_cents, note
)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15);

-- name: SetBaseline :exec
update demand_campaigns set baseline_id = @baseline_id::uuid, updated_at = now() where id = @id;

-- name: HasBaseline :one
select exists (select 1 from portfolio_baselines where id = $1 and campaign_id = $2);

-- name: GetBaseline :one
select b.id, b.campaign_id, b.fiscal_year_id, b.taken_at, coalesce(m.display_name, '') as taken_by, b.envelope_cents,
       b.total_cents, b.inside_cents, b.note,
       (select count(*) from portfolio_baseline_items i where i.baseline_id = b.id) as items,
       (select count(*) from portfolio_baseline_items i where i.baseline_id = b.id and i.inside) as inside_items
from portfolio_baselines b left join members m on m.tenant_id = b.tenant_id and m.id = b.taken_by
where b.id = $1;

-- name: ListBaselines :many
select b.id, b.campaign_id, b.fiscal_year_id, b.taken_at, coalesce(m.display_name, '') as taken_by, b.envelope_cents,
       b.total_cents, b.inside_cents, b.note,
       (select count(*) from portfolio_baseline_items i where i.baseline_id = b.id) as items,
       (select count(*) from portfolio_baseline_items i where i.baseline_id = b.id and i.inside) as inside_items
from portfolio_baselines b left join members m on m.tenant_id = b.tenant_id and m.id = b.taken_by
where b.campaign_id = $1 order by b.taken_at desc, b.id;

-- name: ListBaselineItems :many
select i.element_id, (not coalesce(i.visible, true))::boolean as restricted, i.rank,
       (case when i.visible is false then '' else i.ref end)::text as ref,
       (case when i.visible is false then '' else i.title end)::text as title,
       i.group_value, i.subgroup_value, i.score, i.amount_cents, i.amount_source, i.inside, i.state, coalesce(i.asked_cents, i.amount_cents)::bigint as asked_cents, i.later_cents,
       (case when i.visible is false then '' else i.note end)::text as note,
       coalesce((select name from options where id::text = i.group_value),
                (select title from elements where id::text = i.group_value), i.group_value, '') as group_label,
       coalesce((select name from options where id::text = i.subgroup_value),
                (select title from elements where id::text = i.subgroup_value), i.subgroup_value, '') as subgroup_label
from (
    select b.*, (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)
                 or conf_shared_ok(e.shared_read, conf_viewer())) as visible
    from portfolio_baseline_items b left join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id
    where b.baseline_id = $1
) i
order by i.rank;
