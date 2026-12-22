-- name: ConfirmedRepositoryRole :one
select repository_role from connector_repositories
 where mapping_status='confirmed' and lower(service_name)=lower(sqlc.arg(name)::text) and repository_role <> 'application' limit 1;

-- name: ServiceApplicationUnit :one
select e.unit_id from services sv join elements e on e.tenant_id = sv.tenant_id
		and e.id = sv.application_element_id where sv.id = $1;
