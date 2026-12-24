-- name: ApplicationCriticality :one
select criticality from ext_application where element_id = $1;

-- name: LatestConcludedSecurityTest :one
select t.id, t.ref::text as ref, x.outcome::text as outcome, x.concluded_at from ext_security_test x
join elements t on t.tenant_id = x.tenant_id and t.id = x.element_id and t.deleted_at is null
where x.kind = sqlc.arg(kind) and sqlc.arg(app_id)::uuid = any(x.application_ids) and x.stage = 'concluded'
order by x.concluded_at desc limit 1;

-- name: SecurityTestCadenceMonths :one
select months from sectest_cadence where kind = $1 and criticality = $2;

-- name: RequestProject :one
select project_id from project_requests where request_id = $1 and carries_request_scope;
