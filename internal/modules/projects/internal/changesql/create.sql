-- name: HasProgram :one
select exists (select 1 from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
    where e.id::text = @program_id::text and t.key = @type_key and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)));

-- name: AddProject :exec
insert into ext_project (tenant_id, element_id, template, program_id, deadline) values (app_tenant(), $1, $2, $3, $4);

-- name: SetDates :exec
update elements set start_at = $2, due_at = $3 where id = $1;

-- name: AddPhase :exec
insert into plan_phases (tenant_id, project_id, name, ordinal, gate_enabled, gate_from_model) values (app_tenant(), $1, $2, $3, $4, $4);

-- name: ApprovalState :one
select exists (select 1 from approval_requests where element_id = $1 and subject = 'stage_gate'
        and status in ('approved', 'approved_with_conditions')) as approved,
    coalesce((select array_agg(p.rules->'outcomes'->>'approve' order by p.stage) from approval_policies p where p.type_id = $2 and p.active
       and p.rules->'outcomes'->>'approve' is not null), '{}')::text[] as approve_states;

-- name: TransferAllowed :one
select (r.confidential_root_id is null or
    r.confidential_root_id is not distinct from p.confidential_root_id)::boolean as compatible
    from elements r join elements p on p.tenant_id = r.tenant_id
    where r.id = @request_id and p.id = @project_id;

-- name: HasHolder :one
select exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
    where sh.element_id = @element_id and r.key = @role_key::text);

-- name: LockRequest :exec
select id from elements where id = $1 for update;

-- name: RequestProjects :many
-- I legami della richiesta, prima quelli non annullati e tra questi quello che ne porta budget e interventi.
select pr.project_id::text as project_id, pr.carries_request_scope, coalesce(pr.creation_key::text, '')::text as creation_key,
    (coalesce(o.category, '') = 'cancelled')::boolean as cancelled, (p.deleted_at is not null)::boolean as deleted
    from project_requests pr
    join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id
    left join options o on o.tenant_id = p.tenant_id and o.id = p.state_id
    where pr.request_id = $1
    order by (coalesce(o.category, '') = 'cancelled'), pr.carries_request_scope desc, pr.created_at, pr.project_id;

-- name: UnlinkRequest :exec
delete from project_requests where request_id = $1 and project_id = $2;

-- name: LinkRequest :exec
-- Un progetto aggiuntivo già collegato può diventare quello che porta budget e interventi della richiesta.
insert into project_requests (tenant_id, project_id, request_id, carries_request_scope, creation_key)
    values (app_tenant(), @project_id, @request_id, sqlc.narg(creation_key)::uuid is null, sqlc.narg(creation_key)::uuid)
    on conflict (tenant_id, request_id, project_id) do update set carries_request_scope = true, creation_key = null;

-- name: InheritRoles :many
with ins as (
        insert into role_assignments (tenant_id, element_id, role_id, member_id, group_id, holder_unit_id, holder_include_sub, expires_at)
        select sh.tenant_id, @project_id::uuid, sh.role_id, sh.member_id, sh.group_id, sh.holder_unit_id, sh.holder_include_sub, sh.expires_at from role_assignments sh
        join project_roles pr on pr.tenant_id = sh.tenant_id and pr.role_id = sh.role_id and pr.inherit_from_request
        where sh.element_id = @request_id and assignment_active(sh.valid_from, sh.expires_at) on conflict do nothing
        returning role_id, member_id, group_id)
    select r.key::text as key, r.name, ins.member_id, ins.group_id
    from ins join roles r on r.id = ins.role_id;

-- name: BuildPhase :one
select id::text from plan_phases where project_id = @project_id
    order by (name = any(@names::text[])) desc, ordinal limit 1;

-- name: PendingImpacts :many
select x.element_id, e.title, ap.title as application, x.application_id, x.team_id,
    x.estimate_effort_days, e.start_at, e.due_at, coalesce(o.category, '') as category,
    exists (select 1 from elements c join element_types ct on ct.tenant_id = c.tenant_id and ct.id = c.type_id and ct.key = 'epic'
             where c.tenant_id = e.tenant_id and c.parent_id = e.id and c.deleted_at is null) as has_work
    from delivery_impacts x
    join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
    join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
    left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
    where x.request_id = @request_id
      and (not @restart::bool or coalesce(o.category, '') <> 'cancelled')
      and not exists (select 1 from ext_work_package w
        where (w.impact_id = x.element_id and (not @restart::bool or w.project_id = @project_id))
           or (w.restart_impact_id = x.element_id and w.project_id = @project_id))
    order by impact_priority(x.element_id) nulls last, e.number;

-- name: CopyDependencies :exec
insert into relations (tenant_id, type_id, source_id, target_id, attrs, created_by)
    select r.tenant_id, r.type_id, s.wp, t.wp, '{"kind": "fs", "lag": 0}'::jsonb, sqlc.narg(created_by)::uuid
    from relations r
    join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'depends_on'
    join unnest(@impact_ids::uuid[], @package_ids::uuid[]) s(imp, wp) on s.imp = r.source_id
    join unnest(@impact_ids::uuid[], @package_ids::uuid[]) t(imp, wp) on t.imp = r.target_id
    on conflict do nothing;

-- name: SetState :exec
update elements e set state_id = o.id,
    resolved_at = case when o.category in ('done', 'cancelled') then now() end
    from element_types t join options o on o.tenant_id = t.tenant_id and o.option_set_id = t.state_set_id and o.name = $3
    where e.id = $1 and t.tenant_id = e.tenant_id and t.key = $2;
