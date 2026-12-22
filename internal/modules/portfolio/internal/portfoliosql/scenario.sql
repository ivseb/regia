-- name: ListScenarios :many
select p.simulation,p.id::text as id, p.name, p.cut, p.budget_cents, p.item_keys, m.display_name, p.created_at
from portfolio_scenarios p left join members m on m.tenant_id = p.tenant_id and m.id = p.created_by
order by p.created_at, p.id;

-- name: ScenarioCount :one
select count(*) as total, coalesce(bool_or(lower(name) = lower(sqlc.arg(name)::text)), false)::boolean as named from portfolio_scenarios;

-- name: SaveScenario :one
insert into portfolio_scenarios (tenant_id, id, name, cut, budget_cents, item_keys, created_by,simulation)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(name), sqlc.arg(cut), sqlc.narg(budget_cents), sqlc.arg(item_keys)::text[], sqlc.narg(created_by), sqlc.narg(simulation)::jsonb)
on conflict (tenant_id, lower(name)) do update set name = excluded.name, cut = excluded.cut, budget_cents = excluded.budget_cents,
	simulation=excluded.simulation,item_keys = excluded.item_keys, created_by = excluded.created_by, created_at = now()
returning id::text;

-- name: DeleteScenario :execrows
delete from portfolio_scenarios where id::text = sqlc.arg(id)::text;
