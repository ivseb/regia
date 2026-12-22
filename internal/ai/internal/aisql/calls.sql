-- name: PauseProviderBilling :exec
update ai_providers set billing_error_at = clock_timestamp()
where tenant_id = app_tenant() and id = sqlc.arg(id) and updated_at = sqlc.arg(updated_at);

-- name: RecordCall :exec
insert into ai_calls (tenant_id, member_id, feature, provider, model, tier, input_tokens, output_tokens,
	cost_usd, element_ids, prompt_sha256, outcome, error_code, duration_ms, conversation_id, cache_read_tokens, cache_write_tokens)
values (app_tenant(), sqlc.narg(member_id), sqlc.arg(feature), sqlc.arg(provider), sqlc.arg(model), sqlc.narg(tier), sqlc.arg(input_tokens), sqlc.arg(output_tokens),
	sqlc.arg(cost_usd), sqlc.arg(element_ids), sqlc.arg(prompt_sha256), sqlc.arg(outcome), sqlc.narg(error_code), sqlc.arg(duration_ms), sqlc.narg(conversation_id),
	sqlc.arg(cache_read_tokens), sqlc.arg(cache_write_tokens));

-- name: MarkBudgetWarned :execrows
update ai_settings set budget_warned_month = sqlc.arg(month_start)::text::date
where tenant_id = app_tenant() and (budget_warned_month is null or budget_warned_month < sqlc.arg(month_start)::text::date);

-- name: MonthBudget :one
with m as (
	select date_trunc('month', now() at time zone t.default_timezone) as local_start, t.default_timezone as tz
	from tenants t where t.id = app_tenant())
select to_char(m.local_start, 'YYYY-MM')::text as month, to_char(m.local_start, 'YYYY-MM-DD')::text as month_start,
	coalesce((select sum(c.cost_usd)::float8 from ai_calls c where c.created_at >= (m.local_start at time zone m.tz)), 0)::float8 as spent_usd,
	coalesce((select sum(coalesce(c.input_tokens, 0) + coalesce(c.output_tokens, 0)) from ai_calls c
		where c.created_at >= (m.local_start at time zone m.tz)), 0)::int8 as tokens,
	(select monthly_budget_usd from ai_settings where tenant_id = app_tenant()) as limit_usd,
	(select monthly_token_budget from ai_settings where tenant_id = app_tenant()) as limit_tokens
from m;

-- name: UsageByFeature :many
with w as (select (to_date(sqlc.arg(month)::text, 'YYYY-MM')::timestamp at time zone t.default_timezone) as a,
		((to_date(sqlc.arg(month)::text, 'YYYY-MM') + interval '1 month')::timestamp at time zone t.default_timezone) as z
		from tenants t where t.id = app_tenant())
select coalesce(c.feature, '')::text as key, coalesce(c.feature, '')::text as label, count(*)::int8 as calls,
	coalesce(sum(c.input_tokens), 0)::int8 as input_tokens, coalesce(sum(c.output_tokens), 0)::int8 as output_tokens,
	coalesce(sum(c.cost_usd), 0)::float8 as cost_usd, (count(*) filter (where c.outcome <> 'ok'))::int8 as errors
from ai_calls c, w where c.created_at >= w.a and c.created_at < w.z
group by 1, 2 order by 6 desc, 3 desc limit 50;

-- name: UsageByModel :many
with w as (select (to_date(sqlc.arg(month)::text, 'YYYY-MM')::timestamp at time zone t.default_timezone) as a,
		((to_date(sqlc.arg(month)::text, 'YYYY-MM') + interval '1 month')::timestamp at time zone t.default_timezone) as z
		from tenants t where t.id = app_tenant())
select coalesce(c.provider || ':' || c.model, '')::text as key, coalesce(c.model, '')::text as label, count(*)::int8 as calls,
	coalesce(sum(c.input_tokens), 0)::int8 as input_tokens, coalesce(sum(c.output_tokens), 0)::int8 as output_tokens,
	coalesce(sum(c.cost_usd), 0)::float8 as cost_usd, (count(*) filter (where c.outcome <> 'ok'))::int8 as errors
from ai_calls c, w where c.created_at >= w.a and c.created_at < w.z
group by 1, 2 order by 6 desc, 3 desc limit 50;

-- name: UsageByMember :many
with w as (select (to_date(sqlc.arg(month)::text, 'YYYY-MM')::timestamp at time zone t.default_timezone) as a,
		((to_date(sqlc.arg(month)::text, 'YYYY-MM') + interval '1 month')::timestamp at time zone t.default_timezone) as z
		from tenants t where t.id = app_tenant())
select coalesce(c.member_id::text, '')::text as key, coalesce(m.display_name, '')::text as label, count(*)::int8 as calls,
	coalesce(sum(c.input_tokens), 0)::int8 as input_tokens, coalesce(sum(c.output_tokens), 0)::int8 as output_tokens,
	coalesce(sum(c.cost_usd), 0)::float8 as cost_usd, (count(*) filter (where c.outcome <> 'ok'))::int8 as errors
from ai_calls c left join members m on m.tenant_id = c.tenant_id and m.id = c.member_id, w
where c.created_at >= w.a and c.created_at < w.z
group by 1, 2 order by 6 desc, 3 desc limit 50;

-- name: RecentCalls :many
with w as (select (to_date(sqlc.arg(month)::text, 'YYYY-MM')::timestamp at time zone t.default_timezone) as a,
		((to_date(sqlc.arg(month)::text, 'YYYY-MM') + interval '1 month')::timestamp at time zone t.default_timezone) as z
		from tenants t where t.id = app_tenant())
select c.id::text as id, c.created_at as at, coalesce(m.display_name, '')::text as member, c.feature, c.provider, c.model, coalesce(c.tier, '')::text as tier,
	coalesce(c.input_tokens, 0)::int8 as input_tokens, coalesce(c.output_tokens, 0)::int8 as output_tokens, c.cost_usd::float8 as cost_usd, coalesce(c.outcome, '')::text as outcome,
	coalesce(c.error_code, '')::text as error_code, coalesce(c.duration_ms, 0)::int8 as duration_ms, coalesce(encode(c.prompt_sha256, 'hex'), '')::text as prompt_sha256
from ai_calls c left join members m on m.tenant_id = c.tenant_id and m.id = c.member_id, w
where c.created_at >= w.a and c.created_at < w.z order by c.created_at desc limit 100;
