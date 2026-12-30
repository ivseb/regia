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

-- name: ListHomeUnits :many
-- Le divisioni e i reparti attivi di cui la persona fa parte o risponde; di un team o di un programma vale il
-- reparto che lo contiene.
with recursive up as (
  select u.id, u.parent_id, u.kind from org_units u
  where not u.archived and u.kind <> 'supplier' and (u.manager_id = sqlc.arg(member_id)::uuid
     or exists (select from unit_members um where um.tenant_id = u.tenant_id and um.unit_id = u.id and um.member_id = sqlc.arg(member_id)::uuid))
  union
  select p.id, p.parent_id, p.kind from up join org_units p on p.id = up.parent_id
  where up.kind not in ('division', 'department', 'company')
)
select u.id::text as id, u.name from org_units u
where u.kind in ('division', 'department') and not u.archived and u.id in (select id from up)
order by u.name;

-- name: OwnerUnitShape :one
-- Ci sono divisioni o reparti a cui dare un elemento, e la società (vuota se manca o se ce n'è più d'una).
select exists (select from org_units where kind in ('division', 'department') and not archived) as asks,
  coalesce((select min(id::text) from org_units where kind = 'company' and not archived having count(*) = 1), '')::text as company_id;

-- name: ManagerAbove :one
-- Il responsabile attivo più vicino salendo da un'unità, saltando la persona indicata (vuota: nessuna).
with recursive up as (
  select u.id, u.parent_id, u.name, u.manager_id, 0 as depth from org_units u where u.id = sqlc.arg(unit_id)::uuid and not u.archived
  union all
  select p.id, p.parent_id, p.name, p.manager_id, up.depth + 1 from up join org_units p on p.id = up.parent_id
  where not p.archived and up.depth < 50
)
select m.id::text as member_id, m.display_name as name, up.name as unit from up join members m on m.id = up.manager_id
where m.status = 'active' and m.member_type = 'standard' and (m.access_until is null or m.access_until > now()) and m.id::text <> sqlc.arg(except_id)::text
order by up.depth limit 1;
