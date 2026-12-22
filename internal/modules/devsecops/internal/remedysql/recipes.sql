-- name: ListRecipes :many
select r.id::text as id, r.number, r.package, r.safe_version, r.strategy, r.parent, r.notes, um.display_name as updated_by_name, r.updated_at,
	(select count(*) from vuln_campaigns c where c.tenant_id = r.tenant_id and c.recipe_id = r.id)::int as campaigns
from vuln_recipes r left join members um on um.tenant_id = r.tenant_id and um.id = r.updated_by
where sqlc.arg(package)::text = '' or lower(r.package) = lower(sqlc.arg(package)::text)
order by lower(r.package), r.number desc limit 500;

-- name: RecipeByRef :one
select r.id::text as id, r.number, r.package, r.safe_version, r.strategy, r.parent, r.notes, um.display_name as updated_by_name, r.updated_at,
	(select count(*) from vuln_campaigns c where c.tenant_id = r.tenant_id and c.recipe_id = r.id)::int as campaigns
from vuln_recipes r left join members um on um.tenant_id = r.tenant_id and um.id = r.updated_by
where r.id::text = sqlc.arg(ref)::text or ('RC-' || r.number) = upper(sqlc.arg(ref)::text);

-- name: RecipeByID :one
select r.id::text as id, r.number, r.package, r.safe_version, r.strategy, r.parent, r.notes, um.display_name as updated_by_name, r.updated_at,
	(select count(*) from vuln_campaigns c where c.tenant_id = r.tenant_id and c.recipe_id = r.id)::int as campaigns
from vuln_recipes r left join members um on um.tenant_id = r.tenant_id and um.id = r.updated_by
where r.id::text = sqlc.arg(id)::text;

-- name: InsertRecipe :exec
insert into vuln_recipes (tenant_id, id, number, package, safe_version, strategy, parent, notes, created_by, created_at, updated_by, updated_at)
values (app_tenant(), sqlc.arg(id), (select coalesce(max(number), 0) + 1 from vuln_recipes), sqlc.arg(package), sqlc.arg(safe_version),
	sqlc.arg(strategy), sqlc.arg(parent), sqlc.arg(notes), sqlc.narg(actor_id), sqlc.arg(at), sqlc.narg(actor_id), sqlc.arg(at));

-- name: UpdateRecipe :execrows
update vuln_recipes set package = sqlc.arg(package), safe_version = sqlc.arg(safe_version), strategy = sqlc.arg(strategy), parent = sqlc.arg(parent),
	notes = sqlc.arg(notes), updated_by = sqlc.narg(actor_id), updated_at = sqlc.arg(at)
where id::text = sqlc.arg(ref)::text or ('RC-' || number) = upper(sqlc.arg(ref)::text);

-- name: DeleteRecipe :exec
delete from vuln_recipes where id = sqlc.arg(id);

-- name: RecipeExists :one
select id::text from vuln_recipes where id::text = sqlc.arg(ref)::text or ('RC-' || number) = upper(sqlc.arg(ref)::text);
