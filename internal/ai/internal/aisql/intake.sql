-- name: IntakeRunning :one
select exists(select 1 from request_ai_intake where created_by = $1 and state = 'running' and created_at > now() - interval '15 minutes');

-- name: StartIntake :execrows
insert into request_ai_intake (tenant_id, request_id, created_by) values (app_tenant(), $1, $2)
on conflict do nothing;

-- name: FinishIntake :exec
update request_ai_intake set state = 'done', risk_outcome = sqlc.arg(risk_outcome), impacts_outcome = sqlc.arg(impacts_outcome),
	risk_field = sqlc.narg(risk_field), risk_option_id = sqlc.narg(risk_option_id), risk_reason = sqlc.arg(risk_reason), risk_status = sqlc.narg(risk_status),
	impacts = sqlc.arg(impacts), finished_at = now()
where request_id = sqlc.arg(request_id);

-- name: IntakeRequestInfo :one
select coalesce(d.driver, '')::text as driver, d.is_mandatory, coalesce(to_char(d.regulatory_deadline, 'YYYY-MM-DD'), '')::text as deadline, coalesce(u.name, '')::text as unit
from ext_demand d left join org_units u on u.tenant_id = d.tenant_id and u.id = d.requesting_unit_id
where d.element_id = $1;

-- name: IntakeOfRequest :one
select state, risk_outcome, impacts_outcome, risk_field, risk_option_id, risk_reason, risk_status, impacts, created_at, finished_at
from request_ai_intake where request_id = $1;

-- name: LockIntakeRisk :one
select risk_field, risk_option_id, risk_status from request_ai_intake where request_id = $1 for update;

-- name: DecideIntakeRisk :exec
update request_ai_intake set risk_status = $2, decided_by = $3, decided_at = now() where request_id = $1;
