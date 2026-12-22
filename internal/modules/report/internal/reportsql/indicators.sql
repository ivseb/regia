-- name: ListIndicators :many
select i.id::text as id, i.key, i.name, i.description, i.area, i.numerator, i.denominator, i.aggregate, i.unit, i.period,
    i.target, i.direction, i.warn, i.alert, i.breakdown, i.source, i.enabled, i.starter, i.created_at
from indicators i order by i.starter desc, i.created_at, i.key;

-- name: ListEnabledIndicators :many
select i.id::text as id, i.key, i.name, i.description, i.area, i.numerator, i.denominator, i.aggregate, i.unit, i.period,
    i.target, i.direction, i.warn, i.alert, i.breakdown, i.source, i.enabled, i.starter, i.created_at
from indicators i where i.enabled order by i.created_at, i.key;

-- name: IndicatorByRef :one
select i.id::text as id, i.key, i.name, i.description, i.area, i.numerator, i.denominator, i.aggregate, i.unit, i.period,
    i.target, i.direction, i.warn, i.alert, i.breakdown, i.source, i.enabled, i.starter, i.created_at
from indicators i where i.key = sqlc.arg(ref)::text or i.id::text = sqlc.arg(ref)::text;

-- name: IndicatorKeyTaken :one
select exists (select 1 from indicators where key = $1);

-- name: CreateIndicator :exec
insert into indicators (tenant_id, id, key, name, description, area, numerator, denominator, aggregate, unit, period,
    target, direction, warn, alert, breakdown, source, enabled, created_by)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(key), sqlc.arg(name), sqlc.arg(description), sqlc.arg(area), sqlc.arg(numerator), sqlc.narg(denominator),
    sqlc.arg(aggregate), sqlc.arg(unit), sqlc.arg(period), sqlc.narg(target), sqlc.arg(direction), sqlc.narg(warn), sqlc.narg(alert),
    sqlc.narg(breakdown), sqlc.arg(source), sqlc.arg(enabled), sqlc.narg(created_by));

-- name: UpdateIndicator :exec
update indicators set name = sqlc.arg(name), description = sqlc.arg(description), area = sqlc.arg(area), numerator = sqlc.arg(numerator),
    denominator = sqlc.narg(denominator), aggregate = sqlc.arg(aggregate), unit = sqlc.arg(unit), period = sqlc.arg(period),
    target = sqlc.narg(target), direction = sqlc.arg(direction), warn = sqlc.narg(warn), alert = sqlc.narg(alert),
    breakdown = sqlc.narg(breakdown), source = sqlc.arg(source), enabled = sqlc.arg(enabled), updated_at = now()
where id::text = sqlc.arg(id)::text;

-- name: DeleteIndicator :exec
delete from indicators where id::text = $1;

-- name: InstallStarterIndicator :execrows
insert into indicators (tenant_id, id, key, name, description, area, numerator, denominator, aggregate, unit, period,
    target, direction, warn, alert, breakdown, source, starter, created_by)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(key), sqlc.arg(name), sqlc.arg(description), sqlc.arg(area), sqlc.arg(numerator), sqlc.narg(denominator),
    sqlc.arg(aggregate), sqlc.arg(unit), sqlc.arg(period), sqlc.narg(target), sqlc.arg(direction), sqlc.narg(warn), sqlc.narg(alert),
    sqlc.narg(breakdown), sqlc.arg(source), true, sqlc.narg(created_by))
on conflict (tenant_id, key) do nothing;

-- name: IndicatorHistory :many
select v.indicator_id::text as indicator_id, v.period_start::text as period_start, v.period_end::text as period_end, v.breakdown_value,
    v.numerator, v.denominator, v.value, v.status, v.note, v.detail, v.computed_at
from (select *, row_number() over (partition by indicator_id order by period_start desc) rn
    from indicator_values where breakdown_value is null and indicator_id::text = any(sqlc.arg(ids)::text[])) v
where v.rn <= sqlc.arg(keep)::int order by v.indicator_id, v.period_start;

-- name: IndicatorParts :many
select v.indicator_id::text as indicator_id, v.period_start::text as period_start, v.period_end::text as period_end, v.breakdown_value,
    v.numerator, v.denominator, v.value, v.status, v.note, v.detail, v.computed_at
from indicator_values v
where v.breakdown_value is not null and v.indicator_id::text = any(sqlc.arg(ids)::text[])
  and v.period_start = (select max(t.period_start) from indicator_values t where t.indicator_id = v.indicator_id and t.breakdown_value is null)
order by v.indicator_id, v.value desc nulls last, v.breakdown_value;

-- name: ActiveTenantIDs :many
select id::text from tenants where status = 'active';

-- name: DeleteIndicatorParts :exec
delete from indicator_values where indicator_id::text = sqlc.arg(indicator_id)::text and period_start = sqlc.arg(period_start) and breakdown_value is not null;

-- name: PutIndicatorValue :exec
insert into indicator_values (tenant_id, id, indicator_id, period_start, period_end, breakdown_value, numerator, denominator, value, status, note, detail, computed_at)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(indicator_id)::uuid, sqlc.arg(period_start), sqlc.arg(period_end), sqlc.narg(breakdown_value),
    sqlc.narg(numerator), sqlc.narg(denominator), sqlc.narg(value), sqlc.arg(status), sqlc.arg(note), sqlc.arg(detail), now())
on conflict (tenant_id, indicator_id, period_start, (coalesce(breakdown_value, ''))) do update set
    period_end = excluded.period_end, numerator = excluded.numerator, denominator = excluded.denominator, value = excluded.value,
    status = excluded.status, note = excluded.note, detail = excluded.detail, computed_at = now();

-- name: LastIndicatorComputation :one
select case when true then (select max(computed_at) from indicator_values
    where indicator_id::text = sqlc.arg(indicator_id)::text and period_start = sqlc.arg(period_start) and breakdown_value is null) end as last_at;
