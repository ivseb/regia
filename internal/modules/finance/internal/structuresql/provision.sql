-- name: ProvisionCategory :exec
insert into cost_categories (tenant_id, id, name, code, nature, sourcing)
values (app_tenant(), $1, $2, $3, $4, $5) on conflict do nothing;

-- name: ProvisionFundingSource :exec
insert into funding_sources (tenant_id, id, name, code) values (app_tenant(), $1, 'Budget ordinario', 'ORD')
on conflict do nothing;

-- name: ProvisionSettings :exec
insert into finance_settings (tenant_id, labor_category_id)
values (app_tenant(), (select id from cost_categories where lower(code) = 'pers')) on conflict do nothing;

-- name: PolicyExists :one
select exists (select 1 from approval_policies where stage = $1);

-- name: InsertPolicy :exec
insert into approval_policies (tenant_id, id, name, stage, rules) values (app_tenant(), $1, $2, $3, $4);
