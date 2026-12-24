-- name: HistoryTarget :one
select e.id::text as id, case when exists (select from element_unit_history h where h.element_id = e.id and h.valid_to > sqlc.arg(at)::pg_catalog.timestamptz)
  then (select h.unit_id from element_unit_history h where h.element_id = e.id and h.valid_to > sqlc.arg(at)::pg_catalog.timestamptz order by h.valid_to limit 1)
  else e.unit_id end as unit_id, (e.confidential_root_id is not null)::boolean as confidential
from elements e where (e.id::text = sqlc.arg(ref)::text or e.id = (select element_ref_id(sqlc.arg(ref)::text))) and e.deleted_at is null and e.created_at <= sqlc.arg(at)::pg_catalog.timestamptz;

-- name: OrgReaders :many
select h.m::text as member, r.name as role from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
cross join lateral (select ra.member_id where ra.member_id is not null
  union select g.m from group_effective_members(ra.group_id) g(m) where ra.group_id is not null) h(m)
where ra.unit_id is null and ra.element_id is null and ra.space_id is null and ra.discovery_id is null and ra.config_kind is null
  and ra.valid_from <= sqlc.arg(at)::pg_catalog.timestamptz and coalesce(ra.expires_at, 'infinity') > sqlc.arg(at)::pg_catalog.timestamptz
  and r.permissions && array['*', 'tenant.admin', 'element.read'];

-- name: ElementRoleReaders :many
select h.m::text as member, r.name as role from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
cross join lateral (select ra.member_id where ra.member_id is not null
  union select g.m from group_effective_members(ra.group_id) g(m) where ra.group_id is not null) h(m)
where ra.element_id = sqlc.arg(element_id)::uuid and ra.valid_from <= sqlc.arg(at)::pg_catalog.timestamptz and coalesce(ra.expires_at, 'infinity') > sqlc.arg(at)::pg_catalog.timestamptz;

-- name: ElementPeopleReaders :many
select reporter_id::text as member, 'reporter'::text as kind from elements where id = sqlc.arg(id)::uuid and reporter_id is not null
union all select assignee_id::text, 'assignee' from elements where id = sqlc.arg(id)::uuid and assignee_id is not null;

-- name: UnitOpenness :one
select coalesce((select name from org_units where id = sqlc.arg(unit)::uuid), '')::text as unit_name,
exists (select from unit_chain_at(sqlc.arg(unit)::uuid, sqlc.arg(at)::pg_catalog.timestamptz) c join org_units_at(sqlc.arg(at)::pg_catalog.timestamptz) t on t.id = c.unit_id where t.visibility = 'open') as open_to_internal;

-- name: UnitReaders :many
select r.member_id::text as member, u.name as unit_name, r.kind || '|' || coalesce(r.role_name, '') as kind_role from unit_readers_at(
  array[sqlc.arg(unit)::uuid], array(select unit_id from unit_chain_at(sqlc.arg(unit)::uuid, sqlc.arg(at)::pg_catalog.timestamptz) where depth > 0), sqlc.arg(at)::pg_catalog.timestamptz) r
join org_units u on u.id = r.unit_id;

-- name: ShareReaders :many
with recursive up(id, parent_id) as (
  select id, parent_id from elements where id = sqlc.arg(id)::uuid
  union select e.id, e.parent_id from elements e join up on e.id = up.parent_id
), shared as (
  select distinct s.unit_id from element_shares s where s.element_id in (select id from up) and s.created_at <= sqlc.arg(at)::pg_catalog.timestamptz
)
select distinct r.member_id::text as member, u.name as unit_name from shared s
join org_units u on u.id = s.unit_id
cross join lateral unit_readers_at(array(select unit_subtree_at(s.unit_id, sqlc.arg(at)::pg_catalog.timestamptz)),
  array(select unit_id from unit_chain_at(s.unit_id, sqlc.arg(at)::pg_catalog.timestamptz) where depth > 0), sqlc.arg(at)::pg_catalog.timestamptz) r;

-- name: ViewerNames :many
select m.id::text as id, m.display_name from members m
join elements e on e.id = sqlc.arg(element_id)::uuid
where m.id = any(sqlc.arg(ids)::uuid[]) and (not sqlc.arg(confidential)::boolean or conf_can_see(e.confidential_root_id, m.id));
