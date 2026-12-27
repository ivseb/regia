-- name: TenantID :one
select app_tenant()::text;

-- name: DoraPointsDelete :exec
delete from metric_points where metric_key like 'dora.%' and period = sqlc.arg(period) and at >= sqlc.arg(from_at);

-- name: DoraPointsCount :one
select count(*) from metric_points where metric_key like 'dora.%';

-- name: DoraPointsInsert :exec
insert into metric_points (tenant_id, metric_key, scope, subject_id, subject_element_id, period, at, value, dims)
select app_tenant(), k, sc, sid::uuid, case when sc in ('application', 'asset') then sid::uuid end, pe, t, v, dm::jsonb
from unnest(sqlc.arg(keys)::text[], sqlc.arg(scopes)::text[], sqlc.arg(subjects)::text[], sqlc.arg(periods)::text[], sqlc.arg(ats)::timestamptz[], sqlc.arg(vals)::float8[], sqlc.arg(dims)::text[]) as x(k, sc, sid, pe, t, v, dm)
on conflict (tenant_id, metric_key, scope, period, subject_id, at) do update set value = excluded.value, dims = excluded.dims;

-- name: DoraTenants :many
select distinct tenant_id::text from services;

-- name: DoraTeamName :one
select name from org_units where id::text = sqlc.arg(id) and kind = 'team';

-- name: DoraServiceName :one
select t.name from services t where t.id::text = sqlc.arg(id)
  and not exists (select 1 from elements hx where hx.tenant_id = t.tenant_id and hx.id = t.application_element_id and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id));

-- name: DoraElementName :one
select (e.ref || ' ' || e.title)::text from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.id::text = sqlc.arg(id) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: DoraTeamSubjects :many
select m.subject_id::text as id, t.name from (select distinct subject_id from metric_points where scope = sqlc.arg(scope) and period = sqlc.arg(period) and at >= sqlc.arg(since) and metric_key = 'dora.deploy_frequency') m
join org_units t on t.tenant_id = app_tenant() and t.id = m.subject_id order by t.name;

-- name: DoraServiceSubjects :many
select m.subject_id::text as id, t.name from (select distinct subject_id from metric_points where scope = sqlc.arg(scope) and period = sqlc.arg(period) and at >= sqlc.arg(since) and metric_key = 'dora.deploy_frequency') m
join services t on t.tenant_id = app_tenant() and t.id = m.subject_id
where not exists (select 1 from elements hx where hx.tenant_id = t.tenant_id and hx.id = t.application_element_id and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id)) order by t.name;

-- name: DoraElementSubjects :many
select m.subject_id::text as id, (e.ref || ' ' || e.title)::text as name from (select distinct subject_id from metric_points where scope = sqlc.arg(scope) and period = sqlc.arg(period) and at >= sqlc.arg(since) and metric_key = 'dora.deploy_frequency') m
join elements e on e.tenant_id = app_tenant() and e.id = m.subject_id and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id order by e.title;

-- name: DoraSeries :many
select metric_key, at, value, dims from metric_points
where scope = sqlc.arg(scope) and subject_id::text = sqlc.arg(subject) and period = sqlc.arg(period) and at >= sqlc.arg(since) and metric_key like 'dora.%';

-- name: DoraComputedAt :one
select case when true then max(at) end from metric_points where metric_key = 'dora.deploy_frequency' and period = sqlc.arg(period);

-- name: DoraComparePoints :many
select subject_id::text as id, metric_key, value, dims from metric_points
where scope = sqlc.arg(scope) and period = sqlc.arg(period) and at = sqlc.arg(at) and metric_key like 'dora.%';
