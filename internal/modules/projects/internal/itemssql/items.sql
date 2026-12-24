-- name: IsTeam :one
select exists (select 1 from org_units where kind = 'team' and id::text = $1);

-- name: VisibleElement :one
select exists (select 1 from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
where e.id::text = sqlc.arg(element_id) and t.key = sqlc.arg(type_key) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)));

-- name: HasPhase :one
select exists (select 1 from plan_phases where id::text = sqlc.arg(phase_id) and project_id = sqlc.arg(project_id));

-- name: PackagePhase :one
select phase_id from ext_work_package where element_id = $1;

-- name: AddWorkPackage :exec
insert into ext_work_package (tenant_id, element_id, project_id, phase_id, delivery_mode,
                             application_id, team_id, supplier_id, estimate_effort_days, weight, impact_id, restart_impact_id)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: AddActivity :exec
insert into ext_plan_activity (tenant_id, element_id, project_id, work_package_id, estimate_effort_days)
values (app_tenant(), $1, $2, $3, $4);

-- name: AddMilestone :exec
insert into ext_milestone (tenant_id, element_id, project_id, phase_id, work_package_id, contractual)
values (app_tenant(), $1, $2, $3, $4, $5);

-- name: ResolveElement :one
select e.id from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.id = (select element_ref_id(sqlc.arg(ref)::text)) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: TeamManager :one
select manager_id from org_units where id::text = $1;

-- name: SetDates :exec
update elements set start_at = $2, due_at = $3 where id = $1;

-- name: ClearDependencies :exec
delete from relations r using relation_types rt where rt.tenant_id = r.tenant_id and rt.id = r.type_id
and rt.key = 'depends_on' and r.source_id = $1;

-- name: SetDependency :exec
insert into relations (tenant_id, type_id, source_id, target_id, attrs, created_by)
select app_tenant(), id, sqlc.arg(source_id)::uuid, sqlc.arg(target_id)::uuid, jsonb_build_object('kind', sqlc.arg(kind)::text, 'lag', sqlc.arg(lag)::int), sqlc.narg(created_by)::uuid from relation_types where key = 'depends_on'
on conflict (tenant_id, type_id, source_id, target_id) do update set attrs = excluded.attrs;

-- name: RenameItem :exec
update elements set title = $2 where id = $1;

-- name: AssignItem :exec
update elements set assignee_id = $2 where id = $1;

-- name: EditWorkPackage :exec
update ext_work_package set
    phase_id = case when sqlc.arg(set_phase)::boolean then sqlc.narg(phase_id)::uuid else phase_id end,
    delivery_mode = coalesce(sqlc.narg(delivery_mode)::text, delivery_mode),
    team_id = case when sqlc.arg(set_team)::boolean then sqlc.narg(team_id)::uuid else team_id end,
    application_id = case when sqlc.arg(set_application)::boolean then sqlc.narg(application_id)::uuid else application_id end,
    supplier_id = case when sqlc.arg(set_supplier)::boolean then sqlc.narg(supplier_id)::uuid else supplier_id end,
    estimate_effort_days = case when sqlc.arg(clear_effort)::boolean then null else coalesce(sqlc.narg(estimate_effort_days), estimate_effort_days) end,
    weight = case when sqlc.arg(set_weight)::boolean then sqlc.narg(weight) else weight end
where element_id = sqlc.arg(element_id);

-- name: EditActivity :exec
update ext_plan_activity set estimate_effort_days = case when sqlc.arg(clear_effort)::boolean then null else coalesce(sqlc.narg(estimate_effort_days), estimate_effort_days) end where element_id = sqlc.arg(element_id);

-- name: EditMilestone :exec
update ext_milestone set phase_id = case when sqlc.arg(set_phase)::boolean then sqlc.narg(phase_id)::uuid else phase_id end,
contractual = coalesce(sqlc.narg(contractual)::boolean, contractual) where element_id = sqlc.arg(element_id);

-- name: BumpVersion :exec
update elements set version = version + 1, updated_by = $2 where id = $1;

-- name: HasProofs :one
select (exists (select 1 from ext_progress_claim where work_package_id = sqlc.arg(item_id))
or exists (select 1 from ext_deliverable where work_package_id = sqlc.arg(item_id) and status in ('delivered', 'accepted')))::boolean;

-- name: DeleteItem :exec
update elements set deleted_at = now(), version = version + 1, updated_by = $2
where (id = $1 or id in (select element_id from ext_plan_activity where work_package_id = $1)) and deleted_at is null;

-- name: DeleteDependencies :exec
delete from relations r using relation_types rt where rt.tenant_id = r.tenant_id and rt.id = r.type_id
and rt.key = 'depends_on' and (r.source_id = $1 or r.target_id = $1);

-- name: DeliveryMode :one
select delivery_mode from ext_work_package where element_id = $1;

-- name: CountActivities :one
select count(*) from ext_plan_activity where work_package_id = $1;
