-- name: Contracts :many
select c.id::text as id, c.provider_element_id::text as provider_id, e.ref::text as provider_key, e.title as provider, c.reference, c.service_type, c.services, c.functions,
       c.supports_critical_function as critical_function, c.criticality, c.start_date, c.end_date, c.notice_days, c.annual_cost_cents,
       case when true then c.currency::text end as currency,
       c.data_locations, c.processing_locations, c.subcontractors, c.exit_strategy, c.exit_tested_on, c.governing_law, c.auto_renewal,
       c.rto_minutes, c.rpo_minutes
from ict_contracts c
join elements e on e.tenant_id = c.tenant_id and e.id = c.provider_element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where (sqlc.narg(id)::uuid is null or c.id = sqlc.narg(id)::uuid) and (sqlc.arg(provider_id)::text = '' or c.provider_element_id::text = sqlc.arg(provider_id)::text)
order by c.end_date nulls last, c.reference;

-- name: ContractApplications :many
select e.id::text as id, coalesce(e.ref, '')::text as key, e.title, t.key as type, t.name as type_name, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_cat,
	coalesce((select a.supports_critical_function from ext_application a where a.tenant_id = e.tenant_id and a.element_id = e.id), false)::boolean as critical
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join ict_contract_applications ca on ca.tenant_id = e.tenant_id and ca.application_id = e.id
where ca.contract_id = $1 and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) order by e.title;

-- name: InsertContract :exec
insert into ict_contracts (tenant_id, id, provider_element_id, reference, created_by) values (app_tenant(), $1, $2, $3, $4);

-- name: LockContract :one
select provider_element_id::text from ict_contracts where id::text = $1 for update;

-- name: UpdateContract :exec
update ict_contracts set
	reference = coalesce(nullif(sqlc.arg(reference)::text, ''), reference),
	service_type = coalesce(sqlc.narg(service_type)::text, service_type), services = coalesce(sqlc.narg(services)::text, services),
	functions = coalesce(sqlc.narg(functions)::text, functions),
	supports_critical_function = coalesce(sqlc.narg(critical_function)::boolean, supports_critical_function),
	criticality = case when sqlc.narg(criticality)::text is null then criticality else nullif(sqlc.narg(criticality)::text, '') end,
	start_date = case when sqlc.arg(set_start)::boolean then sqlc.narg(start_date)::date else start_date end,
	end_date = case when sqlc.arg(set_end)::boolean then sqlc.narg(end_date)::date else end_date end,
	notice_days = case when 'notice_days' = any(sqlc.arg(clear)::text[]) then null else coalesce(sqlc.narg(notice_days)::int, notice_days) end,
	annual_cost_cents = case when 'annual_cost_cents' = any(sqlc.arg(clear)::text[]) then null else coalesce(sqlc.narg(annual_cost_cents)::bigint, annual_cost_cents) end,
	currency = case when sqlc.narg(currency)::text is null then currency else nullif(sqlc.narg(currency)::text, '') end,
	data_locations = coalesce(sqlc.narg(data_locations)::text[], data_locations), processing_locations = coalesce(sqlc.narg(processing_locations)::text[], processing_locations),
	subcontractors = coalesce(sqlc.narg(subcontractors)::jsonb, subcontractors), exit_strategy = coalesce(sqlc.narg(exit_strategy)::text, exit_strategy),
	exit_tested_on = case when sqlc.arg(set_exit_tested)::boolean then sqlc.narg(exit_tested_on)::date else exit_tested_on end,
	governing_law = case when sqlc.narg(governing_law)::text is null then governing_law else nullif(sqlc.narg(governing_law)::text, '') end,
	auto_renewal = coalesce(sqlc.narg(auto_renewal)::boolean, auto_renewal),
	expiry_notice_sent_at = case when sqlc.arg(set_end)::boolean then null else expiry_notice_sent_at end,
	updated_at = now()
where id = sqlc.arg(id);

-- name: SetContractRTO :exec
update ict_contracts set rto_minutes = $2 where id = $1;

-- name: SetContractRPO :exec
update ict_contracts set rpo_minutes = $2 where id = $1;

-- name: ClearContractApplications :exec
delete from ict_contract_applications where contract_id = $1;

-- name: AddContractApplication :exec
insert into ict_contract_applications (tenant_id, contract_id, application_id) values (app_tenant(), $1, $2) on conflict do nothing;

-- name: DeleteContract :one
delete from ict_contracts where id::text = $1 returning provider_element_id::text as provider_id, reference;
