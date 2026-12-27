-- name: InsertProviderExt :exec
insert into ext_ict_provider (tenant_id, element_id, legal_name) values (app_tenant(), $1, $2);

-- name: UpdateProviderExt :exec
update ext_ict_provider set
	legal_name = coalesce(nullif(sqlc.arg(legal_name)::text, ''), legal_name),
	lei = case when sqlc.arg(set_lei)::boolean then nullif(sqlc.arg(lei)::text, '') else lei end,
	country = case when sqlc.arg(set_country)::boolean then nullif(sqlc.arg(country)::text, '') else country end,
	provider_type = case when sqlc.arg(set_provider_type)::boolean then nullif(sqlc.arg(provider_type)::text, '') else provider_type end,
	is_intragroup = coalesce(sqlc.narg(is_intragroup), is_intragroup),
	substitutability = case when sqlc.arg(set_substitutability)::boolean then nullif(sqlc.arg(substitutability)::text, '') else substitutability end
where element_id = sqlc.arg(element_id);

-- name: DeleteContractApplications :exec
delete from ict_contract_applications ca using ict_contracts c
where c.tenant_id = ca.tenant_id and c.id = ca.contract_id and c.provider_element_id = $1 and ca.application_id = $2;

-- name: ProviderStats :many
select p.element_id::text as id,
  (select count(*) from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'provided_by'
     join ext_application a on a.tenant_id = r.tenant_id and a.element_id = r.source_id and a.supports_critical_function
     join elements ae on ae.tenant_id = r.tenant_id and ae.id = r.source_id and ae.deleted_at is null and (ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))
     where r.target_id = p.element_id) as critical_apps,
  exists (select 1 from ict_contracts c where c.provider_element_id = p.element_id and c.supports_critical_function) as critical_contract,
  (select count(*) from ict_contracts c where c.provider_element_id = p.element_id) as contracts,
  case when true then (select min(c.end_date) from ict_contracts c where c.provider_element_id = p.element_id and (c.end_date is null or c.end_date >= current_date)) end as next_end
from ext_ict_provider p
where sqlc.narg(element_id)::uuid is null or p.element_id = sqlc.narg(element_id)::uuid;

-- name: ProviderRows :many
select e.id::text as id, e.ref::text as key, e.title as name, coalesce(o.name, '')::text as phase, p.legal_name, p.lei, p.country, p.provider_type, p.is_intragroup as intragroup, p.substitutability
from ext_ict_provider p
join elements e on e.tenant_id = p.tenant_id and e.id = p.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where (sqlc.narg(element_id)::uuid is null or p.element_id = sqlc.narg(element_id)::uuid)
  and (sqlc.arg(search)::text = '' or e.title ilike '%' || sqlc.arg(search)::text || '%' or p.legal_name ilike '%' || sqlc.arg(search)::text || '%' or p.lei = upper(sqlc.arg(search)::text))
order by e.title limit 1000;

-- name: ProviderNames :many
select e.id::text as id, e.ref::text as key, e.title as name from ext_ict_provider p
join elements e on e.tenant_id = p.tenant_id and e.id = p.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
where (sqlc.arg(search)::text = '' or e.title ilike '%' || sqlc.arg(search)::text || '%') order by e.title limit 1000;

-- name: ProviderApplicationTitles :many
select r.target_id::text as provider_id, e.title from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = $1
join elements e on e.tenant_id = r.tenant_id and e.id = r.source_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) order by e.title;

-- name: ProviderFactsRow :one
select country, substitutability, is_intragroup from ext_ict_provider where element_id = $1;

-- name: ApplicationRisksOverThreshold :one
select count(*) from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(rel_key)::text
join ext_risk x on x.tenant_id = r.tenant_id and x.element_id = r.source_id
join risk_matrices m on m.tenant_id = x.tenant_id and m.id = x.matrix_id
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where r.target_id = sqlc.arg(element_id) and x.residual_score > m.appetite_score and coalesce(o.category, '') not in ('done', 'cancelled');

-- name: GroupIDByName :one
select id::text from groups where name = $1;
