-- name: UnitNameByRef :one
select name from org_units where lower(name) = lower(sqlc.arg(ref)::text) or id::text = sqlc.arg(ref)::text limit 1;

-- name: ActiveUnits :many
select id::text as id, name from org_units where not archived order by name;

-- name: GetDashboardLayout :one
select layout from dashboards where owner_id = sqlc.arg(owner_id)::uuid and name = sqlc.arg(name)::text;

-- name: SaveDashboardLayout :exec
insert into dashboards (tenant_id, name, owner_id, layout) values (app_tenant(), sqlc.arg(name), sqlc.arg(owner_id)::uuid, sqlc.arg(layout))
on conflict (tenant_id, owner_id, name) where owner_id is not null do update set layout = excluded.layout, updated_at = now();
