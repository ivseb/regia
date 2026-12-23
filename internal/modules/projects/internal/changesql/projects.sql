-- name: HoldsRoleAmong :many
select distinct sh.element_id::text as id from role_assignments sh where sh.element_id = any(@ids::uuid[])
    and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, @member_id::uuid);

-- name: ProcessKeys :many
select e.id::text as id, p.key from elements e
    join process_versions v on v.tenant_id = e.tenant_id and v.id = e.process_version_id
    join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
    where e.id = any(@ids::uuid[]);

-- name: Installed :one
select exists (select 1 from element_types where key = $1 and archived_at is null);

-- name: WorkPackageFacts :one
select x.delivery_mode, p.title as project, t.name as team, ph.name as phase, sp.title as supplier, p.type_id, p.fields
    from ext_work_package x
    join elements p on (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) and p.tenant_id = x.tenant_id and p.id = x.project_id
    left join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
    left join plan_phases ph on ph.tenant_id = x.tenant_id and ph.id = x.phase_id
    left join elements sp on (sp.confidential_root_id is null or conf_viewer_ok(sp.confidential_root_id)) and sp.tenant_id = x.tenant_id and sp.id = x.supplier_id
    where x.element_id = $1;

-- name: ProjectTemplate :one
select template from ext_project where element_id = $1;

-- name: WithdrawDraft :exec
update ext_change_request set status = 'withdrawn', decided_at = now() where element_id = $1 and status = 'draft';

-- name: MarkMilestone :exec
update ext_milestone set actual_date = case when @done::bool then coalesce(actual_date, current_date) end
    where element_id = @element_id;

-- name: HasProject :one
select exists (select 1 from project_requests where request_id = $1);

-- name: ProjectHeads :many
-- Ciò che serve di un elemento per caricarne il piano; le bozze le vede solo chi le ha aperte.
select e.id::text as id, coalesce(e.ref, '')::text as ref, e.title, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category, e.start_at, e.due_at
from elements e
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.id = any(@ids::uuid[]) and e.deleted_at is null and (not e.is_draft or e.draft_owner_id = sqlc.narg(member_id)::uuid);
