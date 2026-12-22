-- name: LockApplicationsToJoin :exec
select 1 from ext_application where element_id = any(sqlc.arg(ids)::uuid[]) order by element_id for update;

-- name: JoinCompatibility :one
select (count(*) filter (where a.origin <> 'third_party'))::bigint as internal,
	(count(*) filter (where e.confidential_root_id is distinct from t.confidential_root_id))::bigint as confidential
from elements e join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
join elements t on t.tenant_id = e.tenant_id and t.id = sqlc.arg(target)::uuid where e.id = any(sqlc.arg(ids)::uuid[]);

-- name: JoinStatementScope :one
select (count(*) filter (where application_id <> sqlc.arg(target)::uuid))::bigint as lost, (count(*) filter (where application_id = sqlc.arg(target)::uuid))::bigint as gained
from vuln_statements where application_id = any(sqlc.arg(ids)::uuid[]) and revoked_at is null and until >= sqlc.arg(today)::date;

-- name: ServicesOfApplications :many
select id::text as id, name, application_element_id::text as application_id from services where application_element_id = any($1::uuid[]) order by lower(name);

-- name: MoveJoinedExceptions :exec
update vuln_exceptions set application_id = sqlc.arg(target) where application_id = any(sqlc.arg(ids)::uuid[]);

-- name: MoveJoinedFixAttempts :exec
update fix_attempts set application_element_id = sqlc.arg(target) where application_element_id = any(sqlc.arg(ids)::uuid[]);

-- name: RetireJoinedApplications :exec
update ext_application set joined_into = sqlc.arg(target), lifecycle = 'retired'
where element_id = any(sqlc.arg(ids)::uuid[]) or (joined_into = any(sqlc.arg(ids)::uuid[]) and element_id <> sqlc.arg(target));

-- name: UnjoinApplication :execrows
update ext_application set joined_into = null, lifecycle = 'run' where element_id = $1 and joined_into is not null;
