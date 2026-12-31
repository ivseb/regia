-- name: IsSingleValueField :one
select exists (select 1 from field_defs where key = $1 and not is_multi);

-- name: DeleteOtherPhases :exec
delete from demand_campaign_phases
where campaign_id = $1 and not (key = any(sqlc.arg(keys)::text[]));

-- name: UpsertPhase :exec
insert into demand_campaign_phases (tenant_id, campaign_id, key, ordinal, label, starts_on, ends_on)
values (app_tenant(), $1, $2, $3, $4, sqlc.narg(starts_on)::text::date, sqlc.narg(ends_on)::text::date)
on conflict (tenant_id, campaign_id, key) do update
set ordinal = excluded.ordinal, label = excluded.label, starts_on = excluded.starts_on, ends_on = excluded.ends_on;

-- name: ListPhases :many
select key, ordinal, label, starts_on, ends_on
from demand_campaign_phases where campaign_id = $1 order by ordinal;

-- name: FiscalYearName :one
select name from fiscal_years where id = $1;

-- name: HasCampaign :one
select exists (select 1 from demand_campaigns where fiscal_year_id = $1);

-- Se l'organizzazione ha un fondo solo per i progetti, la gara nasce per quei soldi; si cambia nelle regole.
-- name: CreateCampaign :one
insert into demand_campaigns (tenant_id, fiscal_year_id, title, group_field, subgroup_field, note, created_by, fund_id)
values (app_tenant(), @fiscal_year_id, @title, nullif(@group_field::text, ''), nullif(@subgroup_field::text, ''), @note, sqlc.narg(created_by),
  (select f.id from budget_funds f where not f.archived and not exists (select 1 from budget_funds o where not o.archived and o.id <> f.id)))
returning id;

-- name: SetTitle :exec
update demand_campaigns set title = $2, updated_at = now() where id = $1;

-- name: SetGroupField :exec
update demand_campaigns set group_field = nullif(@group_field::text, ''), updated_at = now() where id = @id;

-- name: SetSubgroupField :exec
update demand_campaigns set subgroup_field = nullif(@subgroup_field::text, ''), updated_at = now() where id = @id;

-- name: SetNote :exec
update demand_campaigns set note = $2, updated_at = now() where id = $1;

-- name: SetRules :exec
update demand_campaigns set hold_submissions = @hold_submissions, hold_budgets = @hold_budgets, fund_id = sqlc.narg(fund_id), updated_at = now() where id = @id;

-- name: TouchCampaign :exec
update demand_campaigns set updated_at = now() where id = $1;

-- name: OpenCampaign :exec
update demand_campaigns
set status = 'open', opened_at = now(), opened_by = sqlc.narg(opened_by), updated_at = now()
where id = @id;

-- name: ListInvitedMembers :many
select member_id from demand_campaign_invites where campaign_id = $1;

-- name: GetCampaign :one
select c.id, c.fiscal_year_id, f.name as fiscal_year, c.title, c.status, c.group_field, c.subgroup_field,
       c.opened_at, c.closed_at, c.baseline_id, c.note, case when c.fund_id is null then f.envelope_cents else fund_open_cents(c.fund_id, c.fiscal_year_id, c.id) end as envelope_cents,
       c.created_at, c.hold_submissions, c.hold_budgets, c.fund_id, coalesce((select bf.name from budget_funds bf where bf.id = c.fund_id), '')::text as fund,
       (select count(*) from ext_demand d
        join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null
        where d.campaign_id = c.id and d.merged_into_element_id is null) as requests,
       (select count(*) from demand_campaign_invites i where i.campaign_id = c.id) as invites
from demand_campaigns c join fiscal_years f on f.tenant_id = c.tenant_id and f.id = c.fiscal_year_id
where c.id = $1;

-- name: ListCampaigns :many
select c.id, c.fiscal_year_id, f.name as fiscal_year, c.title, c.status, c.group_field, c.subgroup_field,
       c.opened_at, c.closed_at, c.baseline_id, c.note, case when c.fund_id is null then f.envelope_cents else fund_open_cents(c.fund_id, c.fiscal_year_id, c.id) end as envelope_cents,
       c.created_at, c.hold_submissions, c.hold_budgets, c.fund_id, coalesce((select bf.name from budget_funds bf where bf.id = c.fund_id), '')::text as fund,
       (select count(*) from ext_demand d
        join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null
        where d.campaign_id = c.id and d.merged_into_element_id is null) as requests,
       (select count(*) from demand_campaign_invites i where i.campaign_id = c.id) as invites
from demand_campaigns c join fiscal_years f on f.tenant_id = c.tenant_id and f.id = c.fiscal_year_id
order by f.start_date desc, c.created_at desc;

-- name: ListOpenCampaigns :many
select c.id, c.fiscal_year_id, f.name as fiscal_year, c.title, c.status, c.group_field, c.subgroup_field,
       c.opened_at, c.closed_at, c.baseline_id, c.note, case when c.fund_id is null then f.envelope_cents else fund_open_cents(c.fund_id, c.fiscal_year_id, c.id) end as envelope_cents,
       c.created_at, c.hold_submissions, c.hold_budgets, c.fund_id, coalesce((select bf.name from budget_funds bf where bf.id = c.fund_id), '')::text as fund,
       (select count(*) from ext_demand d
        join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null
        where d.campaign_id = c.id and d.merged_into_element_id is null) as requests,
       (select count(*) from demand_campaign_invites i where i.campaign_id = c.id) as invites
from demand_campaigns c join fiscal_years f on f.tenant_id = c.tenant_id and f.id = c.fiscal_year_id
where c.status = 'open';
