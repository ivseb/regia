-- name: ListDrivers :many
select key, coalesce(name, '')::text as name, archived from request_drivers order by archived, ordinal, key;

-- name: SaveDriver :exec
insert into request_drivers (tenant_id, key, name, ordinal, archived)
values (app_tenant(), sqlc.arg(key), nullif(sqlc.arg(name)::text, ''), sqlc.arg(ordinal), sqlc.arg(archived))
on conflict (tenant_id, key) do update set name = excluded.name, ordinal = excluded.ordinal, archived = excluded.archived;

-- name: ClearDrivers :exec
delete from request_drivers;

-- name: UsedDrivers :many
select distinct driver::text as driver from ext_demand where driver is not null order by 1;
