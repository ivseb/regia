-- name: CreateOrgUnit :exec
insert into org_units (tenant_id, id, name, kind, code, parent_id) values (app_tenant(), $1, $2, $3, $4, $5);

-- name: SearchOrgUnits :many
select id, name, kind, code, parent_id from org_units
where not archived and kind <> 'team' and (sqlc.arg(search)::text = '' or name ilike '%' || sqlc.arg(search) || '%' or code ilike '%' || sqlc.arg(search) || '%')
  and (cardinality(sqlc.arg(ids)::text[]) = 0 or id::text = any(sqlc.arg(ids)))
order by name, id limit nullif(sqlc.arg(max_rows)::bigint, 0);

-- name: ListRequestUnits :many
select id::text, name from org_units
where id = any(sqlc.arg(ids)::uuid[]) and kind = any(sqlc.arg(kinds)::text[]) and not archived
order by name;

-- name: IsRequestUnit :one
select exists (select from org_units
where id::text = sqlc.arg(id) and kind = any(sqlc.arg(kinds)::text[]) and not archived);
