-- name: Categories :many
select id, name, code, parent_id, nature, sourcing, active from cost_categories order by active desc, nature, name;

-- name: GetCategory :one
select id, name, code, parent_id, nature, sourcing, active from cost_categories where id = $1;

-- name: InsertCategory :exec
insert into cost_categories (tenant_id, id, name, code, parent_id, nature, sourcing, active)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7);

-- name: UpdateCategory :exec
update cost_categories set name = $2, code = $3, parent_id = $4, nature = $5, sourcing = $6, active = $7 where id = $1;

-- name: FundingSources :many
select id, name, code, active from funding_sources order by active desc, name;

-- name: GetFundingSource :one
select id, name, code, active from funding_sources where id::text = $1;

-- name: InsertFundingSource :exec
insert into funding_sources (tenant_id, id, name, code) values (app_tenant(), $1, $2, $3);

-- name: UpdateFundingSource :exec
update funding_sources set name = $2, code = $3, active = $4 where id = $1;

-- name: ExchangeRates :many
select currency, valid_on, rate_to_base::float8 as rate_to_base from exchange_rates
where sqlc.arg(currency)::text = '' or currency = upper(sqlc.arg(currency)::text) order by currency, valid_on desc limit 500;

-- name: SaveExchangeRate :exec
insert into exchange_rates (tenant_id, currency, valid_on, rate_to_base) values (app_tenant(), $1, $2, $3)
on conflict (tenant_id, currency, valid_on) do update set rate_to_base = excluded.rate_to_base;

-- name: CountCostsUsingRate :one
-- Costi convertiti con questo cambio: la loro data cade tra il suo giorno e quello del cambio successivo.
select count(*) from cost_entries c where c.currency = sqlc.arg(currency)::text and c.entry_date >= sqlc.arg(valid_on)::date
	and not exists (select 1 from exchange_rates x where x.currency = sqlc.arg(currency)::text and x.valid_on > sqlc.arg(valid_on)::date and x.valid_on <= c.entry_date);

-- name: DeleteExchangeRate :one
delete from exchange_rates where currency = sqlc.arg(currency)::text and valid_on = sqlc.arg(valid_on)::date
returning rate_to_base::float8 as rate_to_base;
