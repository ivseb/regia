-- Le unità che chi chiede può indicare: non team, programmi né l'azienda intera.
-- name: RequestingUnits :many
select u.id::text as key, u.name from org_units u
where not u.archived and u.kind not in ('team', 'program')
  and not (u.parent_id is null and exists (select 1 from org_units c where c.parent_id = u.id and not c.archived))
  and not (u.kind = 'company' and exists (select 1 from org_units c where not c.archived and c.kind in ('division', 'department')))
order by u.name;

-- name: MemberUnit :one
select m.unit_id::text from unit_members m
join org_units u on u.tenant_id = m.tenant_id and u.id = m.unit_id and not u.archived and u.kind not in ('team', 'program')
where m.member_id = $1 and not (u.parent_id is null and exists (select 1 from org_units c where c.parent_id = u.id and not c.archived))
  and not (u.kind = 'company' and exists (select 1 from org_units c where not c.archived and c.kind in ('division', 'department')))
order by (u.manager_id = m.member_id) desc, m.is_primary desc, m.created_at limit 1;

-- name: LedUnits :one
select count(*) as units, coalesce(min(u.id::text), '')::text as first_id from org_units u
where u.manager_id = sqlc.arg(member_id)::uuid and not u.archived and u.kind not in ('team', 'program');

-- name: LastRequestUnit :one
select d.requesting_unit_id from ext_demand d join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id
where e.reporter_id = sqlc.arg(member_id)::uuid and e.deleted_at is null and d.requesting_unit_id is not null order by e.created_at desc limit 1;
