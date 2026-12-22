-- name: ScorecardExists :one
select exists (select 1 from scorecards where key = sqlc.arg(key));

-- name: ElementTypeID :one
select id from element_types where key = sqlc.arg(key);

-- name: InsertStarterScorecard :exec
insert into scorecards (tenant_id, id, key, version, status, type_id, name, description, method,
	scorer_roles, criteria, notes, created_by, published_by, published_at)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(key), 1, 'published', sqlc.arg(type_id)::uuid, sqlc.arg(name), sqlc.arg(description), sqlc.arg(method),
	sqlc.arg(scorer_roles)::text[], sqlc.arg(criteria)::jsonb, sqlc.arg(notes), sqlc.narg(created_by)::uuid, sqlc.narg(created_by)::uuid, now());

-- name: InsertPortfolioSettings :exec
insert into portfolio_settings (tenant_id) values (app_tenant()) on conflict do nothing;
