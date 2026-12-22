-- name: ProjectStages :one
select template, skipped_phases from ext_project where element_id = $1;

-- name: SaveSkippedPhases :exec
update ext_project set skipped_phases = $2 where element_id = $1;

-- name: DeleteEmptyPhase :one
delete from plan_phases p where p.project_id = sqlc.arg(project_id) and lower(p.name) = lower(sqlc.arg(name)::text)
and not exists (select 1 from plan_phases g where g.project_id = sqlc.arg(project_id) and (g.gate_status <> 'open' or g.gate_request_id is not null))
and not exists (select 1 from ext_work_package w where w.phase_id = p.id)
and not exists (select 1 from ext_milestone m where m.phase_id = p.id)
and not exists (select 1 from ext_deliverable d where d.plan_phase_id = p.id and d.status <> 'cancelled')
returning p.ordinal;

-- name: PhasePosition :one
select
exists (select 1 from plan_phases where project_id = sqlc.arg(project_id) and lower(name) = lower(sqlc.arg(name)::text)) as present,
coalesce((select max(ordinal) + 1 from plan_phases where project_id = sqlc.arg(project_id) and lower(name) = any(sqlc.arg(earlier_names)::text[])), 0)::int as ordinal,
coalesce((select max(p.ordinal) + 1 from plan_phases p where p.project_id = sqlc.arg(project_id) and (p.gate_status <> 'open'
    or exists (select 1 from ext_work_package w join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id
        left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
        where w.phase_id = p.id and e.deleted_at is null and o.category in ('in_progress', 'done')))), 0)::int as passed;

-- name: AddTemplatePhase :exec
insert into plan_phases (tenant_id, project_id, name, ordinal, gate_enabled, gate_from_model) values (app_tenant(), $1, $2, $3, $4, $4);
