-- name: ListAdviceAreas :many
select a.key, a.name, coalesce(u.id::text, '')::text as unit_id, coalesce(u.name, '')::text as unit, coalesce(m.display_name, '')::text as lead,
       (select count(*) from unit_members um where um.tenant_id = u.tenant_id and um.unit_id = u.id
         and (um.valid_to is null or um.valid_to >= current_date))::int as members, a.needed,
       coalesce((select array_agg(y.name order by y.name) from review_types y where y.tenant_id = a.tenant_id and y.area_key = a.key and not y.archived), '{}')::text[] as types,
       (select count(*) from ext_review x join review_types y on y.tenant_id = x.tenant_id and y.id = x.review_type_id
         where y.tenant_id = a.tenant_id and y.area_key = a.key and x.unit_id is null and x.superseded_by is null
           and x.stage not in ('concluded', 'cancelled'))::int as waiting
from advice_areas a
left join org_units u on u.tenant_id = a.tenant_id and u.id = a.unit_id
left join members m on m.tenant_id = u.tenant_id and m.id = u.manager_id
order by a.name, a.key;

-- name: AdviceAreaUnit :one
select coalesce(unit_id::text, '')::text as unit_id from advice_areas where key = sqlc.arg(key)::text;

-- name: InsertAdviceArea :exec
insert into advice_areas (tenant_id, key, name, unit_id) values (app_tenant(), sqlc.arg(key), sqlc.arg(name), sqlc.narg(unit_id)::uuid)
on conflict (tenant_id, key) do nothing;

-- name: UnitForArea :one
-- L'unità che ha già il codice della competenza o, in mancanza, il suo nome.
select u.id::text from org_units u where u.kind <> 'supplier' and not u.archived
  and (u.code = sqlc.arg(key)::text or lower(u.name) = lower(sqlc.arg(name)::text))
order by coalesce(u.code = sqlc.arg(key)::text, false) desc, u.created_at limit 1;

-- name: UpdateAdviceArea :exec
update advice_areas set name = sqlc.arg(name), unit_id = sqlc.narg(unit_id)::uuid, needed = sqlc.arg(needed), updated_at = now()
where key = sqlc.arg(key)::text;

-- name: MoveAreaTypes :exec
-- Un tipo affidato a mano a un'altra unità resta dov'è.
update review_types set unit_id = sqlc.narg(unit_id)::uuid, updated_at = now()
where area_key = sqlc.arg(area_key)::text and unit_id is not distinct from sqlc.narg(before)::uuid;

-- name: ArchiveAreaTypes :exec
update review_types set archived = sqlc.arg(archived), updated_at = now() where area_key = sqlc.arg(area_key)::text and archived <> sqlc.arg(archived);

-- name: AreaReviewsWithoutUnit :many
select x.element_id::text as id, coalesce(sup.resolved_at is not null, false)::bool as closed from ext_review x
join review_types y on y.tenant_id = x.tenant_id and y.id = x.review_type_id and y.area_key = sqlc.arg(area_key)::text
left join elements sup on sup.tenant_id = x.tenant_id and sup.id = coalesce(x.request_id, x.project_id)
where x.unit_id is null and x.superseded_by is null and x.stage not in ('concluded', 'cancelled') order by x.element_id;

-- name: SetReviewUnit :exec
update ext_review set unit_id = sqlc.arg(unit_id)::uuid where element_id = sqlc.arg(element_id)::uuid;

-- name: SetAreaRequirementsUnit :many
update ext_requirement set verifier_unit_id = sqlc.arg(unit_id)::uuid
where verifier_area = sqlc.arg(area_key)::text and verifier_unit_id is null and verifier_role is null returning element_id::text;
