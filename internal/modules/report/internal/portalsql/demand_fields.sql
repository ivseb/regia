-- name: DemandEditData :one
select requesting_unit_id, driver, is_mandatory, regulatory_deadline, desired_date from ext_demand where element_id = $1;

-- name: DemandShownValues :one
select u.name, d.driver, d.is_mandatory, d.regulatory_deadline, d.desired_date
from ext_demand d left join org_units u on u.tenant_id = d.tenant_id and u.id = d.requesting_unit_id
where d.element_id = $1;

-- name: RequestSponsor :one
select m.id::text as id, m.display_name from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'sponsor'
join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
where sh.element_id = sqlc.arg(element_id)::uuid order by m.display_name limit 1;

-- I dati della domanda che il modulo chiede: ognuno cambia solo se il suo flag è acceso, e un valore vuoto lo svuota.
-- name: UpdatePortalDemand :exec
update ext_demand set
  requesting_unit_id  = case when sqlc.arg(set_unit)::bool then sqlc.narg(unit)::uuid else requesting_unit_id end,
  driver              = case when sqlc.arg(set_driver)::bool then sqlc.narg(driver)::text else driver end,
  is_mandatory        = case when sqlc.arg(set_mandatory)::bool then sqlc.arg(mandatory)::bool else is_mandatory end,
  regulatory_deadline = case when sqlc.arg(set_deadline)::bool then sqlc.narg(deadline)::date else regulatory_deadline end,
  desired_date        = case when sqlc.arg(set_desired)::bool then sqlc.narg(desired)::date else desired_date end
where element_id = sqlc.arg(element_id);
