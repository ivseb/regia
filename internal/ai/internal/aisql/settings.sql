-- name: HasActiveRegulation :one
select exists (select 1 from tenant_frameworks tf
	join framework_versions v on v.id = tf.framework_version_id
	join frameworks f on f.id = v.framework_id
	where tf.tenant_id = app_tenant() and tf.status = 'active' and f.kind in ('regulation','directive'));

-- name: LoadAISettings :one
select enabled, mask_personal_data, monthly_budget_usd, monthly_token_budget, retention_days,
	fast_provider_id, fast_model, deep_provider_id, deep_model, routes, mcp_enabled, fast_reasoning, deep_reasoning,
	submit_analysis
from ai_settings where tenant_id = app_tenant();

-- name: SaveAISettings :exec
insert into ai_settings (tenant_id, enabled, mask_personal_data, monthly_budget_usd, monthly_token_budget,
	retention_days, fast_provider_id, fast_model, deep_provider_id, deep_model, routes, mcp_enabled, fast_reasoning, deep_reasoning,
	submit_analysis, updated_at)
values (app_tenant(), sqlc.arg(enabled), sqlc.arg(mask_personal_data), sqlc.narg(monthly_budget_usd), sqlc.narg(monthly_token_budget),
	sqlc.arg(retention_days), sqlc.narg(fast_provider_id), sqlc.narg(fast_model), sqlc.narg(deep_provider_id), sqlc.narg(deep_model),
	sqlc.arg(routes), sqlc.arg(mcp_enabled), sqlc.arg(fast_reasoning), sqlc.arg(deep_reasoning), sqlc.arg(submit_analysis), now())
on conflict (tenant_id) do update set enabled = excluded.enabled, mask_personal_data = excluded.mask_personal_data,
	monthly_budget_usd = excluded.monthly_budget_usd, monthly_token_budget = excluded.monthly_token_budget,
	retention_days = excluded.retention_days, fast_provider_id = excluded.fast_provider_id, fast_model = excluded.fast_model,
	deep_provider_id = excluded.deep_provider_id, deep_model = excluded.deep_model, routes = excluded.routes,
	mcp_enabled = excluded.mcp_enabled, fast_reasoning = excluded.fast_reasoning, deep_reasoning = excluded.deep_reasoning,
	submit_analysis = excluded.submit_analysis, updated_at = now();

-- name: ListProviders :many
-- used_by: i livelli («deep», «fast») e le funzioni con una strada propria che usano il fornitore. Finché ce n'è uno non si toglie.
select id::text as id, kind, name, coalesce(base_url, '')::text as base_url, secret_enc, no_tools_models,
	price_input_usd, price_output_usd, coalesce(region, '')::text as region, coalesce(project_id, '')::text as project_id,
	coalesce(billing_error_at > now() - interval '5 minutes', false)::boolean as billing_paused, updated_at,
	array(select u.key from ai_settings s
		cross join lateral (values (1, 'deep', s.deep_provider_id::text), (2, 'fast', s.fast_provider_id::text)
			union all select 3, r.key, r.value->>'provider_id'
			from jsonb_each(case when jsonb_typeof(s.routes) = 'object' then s.routes else '{}'::jsonb end) r) u(place, key, provider)
		where s.tenant_id = app_tenant() and u.provider = ai_providers.id::text order by u.place, u.key)::text[] as used_by
from ai_providers order by created_at, name;

-- name: CountProviders :one
select count(*) from ai_providers;

-- name: CreateProvider :exec
insert into ai_providers (tenant_id, id, kind, name, base_url, secret_enc, no_tools_models, price_input_usd, price_output_usd,
	region, project_id)
values (app_tenant(), sqlc.arg(id), sqlc.arg(kind), sqlc.arg(name), sqlc.narg(base_url), sqlc.arg(secret_enc), sqlc.arg(no_tools_models),
	sqlc.narg(price_input_usd), sqlc.narg(price_output_usd), sqlc.narg(region), sqlc.narg(project_id));

-- name: UpdateProvider :exec
update ai_providers set name = sqlc.arg(name), base_url = sqlc.narg(base_url), secret_enc = sqlc.arg(secret_enc), no_tools_models = sqlc.arg(no_tools_models),
	price_input_usd = sqlc.narg(price_input_usd), price_output_usd = sqlc.narg(price_output_usd), region = sqlc.narg(region), project_id = sqlc.narg(project_id),
	billing_error_at = case when secret_enc is distinct from sqlc.arg(secret_enc) or base_url is distinct from sqlc.narg(base_url)
		or project_id is distinct from sqlc.narg(project_id) then null else billing_error_at end, updated_at = now()
where id = sqlc.arg(id);

-- name: DeleteProvider :exec
delete from ai_providers where id = $1;

-- name: LockProviderVersion :one
select updated_at from ai_providers where id = $1 for update;

-- name: MarkNoToolsModels :exec
update ai_providers set no_tools_models = $2, updated_at = now() where id = $1;
