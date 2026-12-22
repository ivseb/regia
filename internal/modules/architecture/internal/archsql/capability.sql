-- name: CapabilityTree :many
-- Le capability in ordine di albero (genitore prima dei figli, fratelli per posizione e nome), con livello e percorso.
with recursive caps as (
	select e.id, e.parent_id, e.title, c.position from elements e
	join ext_capability c on c.tenant_id = e.tenant_id and c.element_id = e.id
	where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
), tree(id, level, path, sort) as (
	select id, 1, array[title], array[lpad(position::text, 6, '0') || lower(title)] from caps
	where parent_id is null or parent_id not in (select id from caps)
	union all
	select c.id, t.level + 1, t.path || c.title, t.sort || (lpad(c.position::text, 6, '0') || lower(c.title))
	from caps c join tree t on c.parent_id = t.id where t.level < 20
)
select e.id, e.ref::text as ref, e.title, e.body_text::text as body_text, c.code, case when tree.level = 1 then null else e.parent_id end as parent_id,
	tree.level::int as level, tree.path::text[] as path, c.criticality, c.position, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category, c.owner_unit_id, u.name as owner_unit
from tree
join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = tree.id
join ext_capability c on c.tenant_id = e.tenant_id and c.element_id = e.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join org_units u on u.tenant_id = c.tenant_id and u.id = c.owner_unit_id
where sqlc.arg(only_id)::text = '' or e.id::text = sqlc.arg(only_id)::text
order by tree.sort;

-- name: CapabilityLinks :many
select r.target_id as capability_id, e.id, e.ref::text as ref, e.title, t.key as type_key, a.code, a.criticality, coalesce(a.supports_critical_function, false)::boolean as dora,
	a.time_rating, tm.name as team, (coalesce(o.category, '') = 'done')::boolean as retired
from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.ea_category = 'capability'
join elements e on e.tenant_id = r.tenant_id and e.id = r.source_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
left join org_units tm on tm.tenant_id = a.tenant_id and tm.id = a.owner_team_id
where r.target_id = any(sqlc.arg(ids)::uuid[]) order by e.title;

-- name: NextCapabilityPosition :one
select coalesce(max(c.position) + 10, 0)::int from ext_capability c
join elements e on e.tenant_id = c.tenant_id and e.id = c.element_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.parent_id is not distinct from sqlc.narg(parent_id)::uuid and e.id <> sqlc.arg(element_id);

-- name: InsertCapability :exec
insert into ext_capability (tenant_id, element_id, position) values (app_tenant(), $1, $2);

-- name: WriteCapability :exec
update ext_capability set
	code = case when sqlc.arg(set_code)::boolean then sqlc.narg(code)::text else code end,
	criticality = case when sqlc.arg(set_criticality)::boolean then nullif(sqlc.arg(criticality)::text, '') else criticality end,
	position = coalesce(sqlc.narg(position)::int, position),
	owner_unit_id = case when sqlc.arg(set_owner_unit)::boolean then sqlc.narg(owner_unit_id)::uuid else owner_unit_id end
where element_id = sqlc.arg(element_id);

-- name: CapabilityAncestors :one
-- Risale dal genitore: dice se l'elemento indicato è fra gli antenati e quanti livelli ci sono.
with recursive up(id, parent_id, n) as (
		select id, parent_id, 1 from elements where id = sqlc.arg(parent_id)
		union all select e.id, e.parent_id, up.n + 1 from elements e join up on e.id = up.parent_id where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and up.n < 50
	) select coalesce(bool_or(id::text = sqlc.arg(element_id)::text), false)::boolean as cycle, count(*) as depth from up;

-- name: CapabilityDepthBelow :one
with recursive down(id, n) as (
		select sqlc.arg(element_id)::uuid, 0 union all select e.id, d.n + 1 from elements e join down d on e.parent_id = d.id where d.n < 50 and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	) select max(n)::int from down;

-- name: MoveElementParent :exec
update elements set parent_id = sqlc.narg(parent_id)::uuid, version = version + 1, updated_at = now(), updated_by = sqlc.narg(member_id)::uuid where id = sqlc.arg(id);
