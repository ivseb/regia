-- name: ListAssets :many
select e.id, e.ref::text as ref, e.title, e.body_text::text as body_text, x.kind, coalesce(o.name, '')::text as state, x.owner_unit_id, u.name as owner_unit
from elements e
join ext_logical_asset x on x.tenant_id = e.tenant_id and x.element_id = e.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join org_units u on u.tenant_id = x.tenant_id and u.id = x.owner_unit_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) order by e.title;

-- name: AssetComponents :many
select r.source_id as asset_id, e.id, e.ref::text as ref, a.code, e.title, rt.key as relation, t.name as team, a.criticality
from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key in ('composed_of', 'uses')
join elements e on e.tenant_id = r.tenant_id and e.id = r.target_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
where r.source_id = any(sqlc.arg(ids)::uuid[]) order by rt.key, e.title;

-- name: InsertLogicalAsset :exec
insert into ext_logical_asset (tenant_id, element_id, kind, owner_unit_id) values (app_tenant(), $1, $2, sqlc.narg(owner_unit_id)::uuid);

-- name: LogicalAssetByName :one
select e.id from elements e join ext_logical_asset x on x.tenant_id = e.tenant_id and x.element_id = e.id
where lower(e.title) = lower(sqlc.arg(name)::text) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) limit 1;

-- name: InsertRelationByKey :execrows
insert into relations (tenant_id, id, type_id, source_id, target_id, created_by)
select app_tenant(), sqlc.arg(id), rt.id, sqlc.arg(source_id), sqlc.arg(target_id), sqlc.narg(member_id)::uuid from relation_types rt where rt.key = sqlc.arg(key)
on conflict do nothing;

-- name: DeleteRelationsByKeys :execrows
delete from relations r using relation_types rt
where rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = any(sqlc.arg(keys)::text[]) and r.source_id = sqlc.arg(source_id) and r.target_id = sqlc.arg(target_id);

-- name: ElementHasType :one
select exists (select 1 from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
where e.id::text = sqlc.arg(id)::text and t.key = sqlc.arg(type_key) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)));

-- name: DeleteOtherCompositions :exec
delete from relations r using relation_types rt where rt.tenant_id = r.tenant_id and rt.id = r.type_id
	and rt.key in ('composed_of', 'uses') and rt.key <> sqlc.arg(keep_key)::text and r.source_id = sqlc.arg(source_id) and r.target_id = sqlc.arg(target_id);

-- name: LogicalAssetFacts :one
select x.kind, x.owner_unit_id, u.name as owner_unit from ext_logical_asset x
left join org_units u on u.tenant_id = x.tenant_id and u.id = x.owner_unit_id where x.element_id = $1;

-- name: SetLogicalAssetKind :exec
update ext_logical_asset set kind = $2 where element_id = $1;

-- name: SetLogicalAssetOwner :one
-- Restituisce il nome dell'unità, vuoto se non ne risponde più nessuna. L'unità della scheda, che decide chi vede e
-- modifica l'asset, è la stessa.
with el as (
  update elements e set unit_id = sqlc.narg(owner_unit_id)::uuid where e.id = sqlc.arg(element_id)
)
update ext_logical_asset x set owner_unit_id = sqlc.narg(owner_unit_id)::uuid where x.element_id = sqlc.arg(element_id)
returning coalesce((select u.name from org_units u where u.tenant_id = x.tenant_id and u.id = sqlc.narg(owner_unit_id)::uuid), '')::text as owner_unit;
