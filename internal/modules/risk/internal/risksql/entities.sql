-- name: Entities :many
select id::text as id, lei, name, country, entity_type, competent_authority, is_register_holder, parent_lei, parent_name,
	included_on, excluded_on, notes from ict_entities
where (not sqlc.arg(holder_only)::bool or is_register_holder)
  and (sqlc.narg(ref)::text is null or id::text = sqlc.narg(ref) or lei = upper(sqlc.narg(ref)))
order by is_register_holder desc, lower(name), lei;

-- name: EntityNames :many
select lei, name from ict_entities;

-- name: EntityContracts :many
select ce.entity_id::text as entity_id, c.id::text as id, c.reference, e.ref::text as provider_key, e.title as provider
from ict_contract_entities ce
join ict_contracts c on c.tenant_id = ce.tenant_id and c.id = ce.contract_id
join elements e on e.tenant_id = c.tenant_id and e.id = c.provider_element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where ce.entity_id::text = any(sqlc.arg(ids)::text[]) order by c.reference;

-- name: InsertEntity :exec
insert into ict_entities (tenant_id, id, lei, name, created_by) values (app_tenant(), $1, $2, $3, $4);

-- name: ClearRegisterHolder :exec
update ict_entities set is_register_holder = false, updated_at = now() where is_register_holder and id <> $1;

-- name: UpdateEntity :exec
update ict_entities set
	lei = coalesce(nullif(sqlc.arg(lei)::text, ''), lei), name = coalesce(nullif(sqlc.arg(name)::text, ''), name),
	country = case when sqlc.narg(country)::text is null then country else nullif(sqlc.narg(country), '') end,
	entity_type = coalesce(sqlc.narg(entity_type), entity_type), competent_authority = coalesce(sqlc.narg(competent_authority), competent_authority),
	is_register_holder = coalesce(sqlc.narg(is_register_holder), is_register_holder),
	parent_lei = case when sqlc.narg(parent_lei)::text is null then parent_lei else nullif(sqlc.narg(parent_lei), '') end,
	parent_name = coalesce(sqlc.narg(parent_name), parent_name),
	included_on = case when sqlc.arg(set_included)::bool then sqlc.narg(included_on)::date else included_on end,
	excluded_on = case when sqlc.arg(set_excluded)::bool then sqlc.narg(excluded_on)::date else excluded_on end,
	notes = coalesce(sqlc.narg(notes), notes), updated_at = now()
where id = sqlc.arg(id);

-- name: EntityParent :one
select lei, coalesce(parent_lei, '')::text as parent from ict_entities where id = $1;

-- name: DeleteEntity :one
delete from ict_entities where id::text = $1 or lei = upper($1) returning id::text as id, lei;

-- name: ClearContractEntities :exec
delete from ict_contract_entities where contract_id = $1;

-- name: AddContractEntity :exec
insert into ict_contract_entities (tenant_id, contract_id, entity_id) values (app_tenant(), $1, $2) on conflict do nothing;

-- name: ContractEntities :many
select en.id::text as id, en.lei, en.name from ict_contract_entities ce
join ict_entities en on en.tenant_id = ce.tenant_id and en.id = ce.entity_id
where ce.contract_id = $1 order by en.is_register_holder desc, lower(en.name);
