-- name: TeamsSearch :many
select t.id, t.name, t.manager_id as lead_id, m.display_name as lead,
	(select count(*) from ext_application a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id where a.owner_team_id = t.id and e.deleted_at is null) as applications,
	case when true then unit_weekly_hours(t.id)::float8 / 8 end as capacity_days_week, t.parent_id as parent_id
from org_units t left join members m on m.tenant_id = t.tenant_id and m.id = t.manager_id
where t.kind = 'team' and not t.archived and (sqlc.arg(q)::text = '' or t.name ilike '%' || sqlc.arg(q)::text || '%') and (cardinality(sqlc.arg(ids)::text[]) = 0 or t.id::text = any(sqlc.arg(ids)::text[]))
order by t.name, t.id limit nullif(sqlc.arg(row_limit)::int, 0);

-- name: OrgUnitKind :one
select kind from org_units where id::text = $1;

-- name: TeamNameTaken :one
select exists (select 1 from org_units where kind = 'team' and lower(name) = lower($1));

-- name: InsertTeam :exec
insert into org_units (tenant_id, id, name, kind, manager_id, parent_id)
values (app_tenant(), sqlc.arg(id), sqlc.arg(name), 'team', sqlc.narg(lead_id)::uuid, sqlc.narg(parent_id)::uuid);

-- name: UpdateTeam :execrows
update org_units set name = coalesce(nullif(trim(sqlc.arg(name)::text), ''), name), manager_id = sqlc.narg(lead_id)::uuid,
	parent_id = case when sqlc.arg(set_parent)::boolean then sqlc.narg(parent_id)::uuid else parent_id end
where kind = 'team' and id = sqlc.arg(id);
