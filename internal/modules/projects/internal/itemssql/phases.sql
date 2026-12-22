-- name: OpenPhaseSlot :exec
update plan_phases set ordinal = ordinal + 1 where project_id = sqlc.arg(project_id) and ordinal >= sqlc.arg(ordinal)::bigint;

-- name: NextOrdinal :one
select coalesce(max(ordinal) + 1, 0)::int from plan_phases where project_id = $1;

-- name: AddPhase :one
insert into plan_phases (tenant_id, project_id, name, ordinal, gate_enabled) values (app_tenant(), sqlc.arg(project_id), sqlc.arg(name), sqlc.arg(ordinal)::bigint, sqlc.arg(gate_enabled)) returning id;

-- name: PhaseProject :one
select project_id from plan_phases where id::text = $1;

-- name: LockPhase :one
select name, gate_status, gate_request_id, gate_from_model, gate_enabled from plan_phases where id::text = $1 for update;

-- name: CountPhases :one
select count(*) from plan_phases where project_id = $1;

-- name: MovePhase :exec
with cur as (select ordinal o from plan_phases where id::text = sqlc.arg(phase_id))
update plan_phases set ordinal = case
  when id::text = sqlc.arg(phase_id) then sqlc.arg(ordinal)::int
  when ordinal > (select o from cur) and ordinal <= sqlc.arg(ordinal)::int then ordinal - 1
  when ordinal < (select o from cur) and ordinal >= sqlc.arg(ordinal)::int then ordinal + 1
  else ordinal end
where project_id = sqlc.arg(project_id);

-- name: EditPhase :exec
update plan_phases set gate_context = coalesce(gate_context,name), name = coalesce(sqlc.narg(name)::text, name), gate_enabled = coalesce(sqlc.narg(gate_enabled)::boolean, gate_enabled),
        waiver = case when sqlc.narg(gate_enabled)::boolean = false and gate_status = 'pending' then '' else waiver end,
 gate_request_id = case when sqlc.narg(gate_enabled)::boolean = false and gate_status = 'pending' then null else gate_request_id end,
        gate_status = case when sqlc.narg(gate_enabled)::boolean = false and gate_status = 'pending' then 'open' else gate_status end
        where id::text = sqlc.arg(phase_id);

-- name: CancelRequest :execrows
update approval_requests set status = 'cancelled', closed_at = now() where id::text = $1 and status = 'pending';

-- name: SkipSteps :exec
update approval_steps set decision = 'skipped' where request_id::text = $1 and decision = 'pending';

-- name: RefreshAssignees :exec
select approval_refresh_assignees(sqlc.arg(request_id)::uuid);

-- name: LockGate :one
select gate_status, gate_request_id from plan_phases where id::text = $1 for update;

-- name: RemovePhase :one
delete from plan_phases where id::text = $1 returning name, ordinal;

-- name: ClosePhaseSlot :exec
update plan_phases set ordinal = ordinal - 1 where project_id = $1 and ordinal > $2;

-- name: LockProject :exec
select id from elements where id=$1 for update;

-- name: ProtectedStructure :one
with positions as (
select coalesce((select ordinal from plan_phases where id::text=sqlc.arg(phase_id)),2147483647) start_at
)
select (exists(select 1 from plan_baselines where project_id=sqlc.arg(project_id))
or exists(select 1 from plan_phases pp,positions where project_id=sqlc.arg(project_id)
and (gate_from_model or gate_status in ('pending','approved'))
and ordinal between least(start_at,coalesce(sqlc.narg(position)::bigint,start_at))
and greatest(start_at,case when sqlc.arg(remove_phase)::boolean then 2147483647 else coalesce(sqlc.narg(position)::bigint,start_at) end))
or (sqlc.arg(remove_phase)::boolean and (exists(select 1 from ext_deliverable where plan_phase_id::text=sqlc.arg(phase_id))
or exists(select 1 from ext_work_package where phase_id::text=sqlc.arg(phase_id))
or exists(select 1 from ext_milestone where phase_id::text=sqlc.arg(phase_id)))))::boolean;
