-- name: MissingRoles :many
select p.id::text as project_id, r.key, r.name from unnest(@project_ids::uuid[]) as p(id)
cross join project_roles pr
join roles r on r.tenant_id = pr.tenant_id and r.id = pr.role_id
where pr.required and not exists (select 1 from role_assignments sh where sh.element_id = p.id and sh.role_id = pr.role_id)
order by pr.ordinal;

-- name: OpenChanges :many
select e.parent_id::text as project_id, count(*) as open from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = @type_key::text
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.parent_id = any(@project_ids::uuid[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and coalesce(o.category, '') not in ('done', 'cancelled')
group by e.parent_id;

-- name: Risks :many
-- scope_ids e project_ids vanno in coppia: la voce (il progetto stesso, una sua richiesta o una sua parte) e il progetto
-- a cui appartiene. Per ogni progetto i rischi collegati, una volta ciascuno, al massimo venti.
with scope as (
  select s.id, s.project_id from unnest(@scope_ids::uuid[], @project_ids::uuid[]) as s(id, project_id)
), linked as (
  select s.project_id, s.id as via_id, rel.target_id as risk_id, rel.created_by from scope s join relations rel on rel.source_id = s.id
  union all
  select s.project_id, s.id, rel.source_id, rel.created_by from scope s join relations rel on rel.target_id = s.id
    and not exists (select 1 from scope o where o.project_id = s.project_id and o.id = rel.source_id)
), found as (
  select distinct on (l.project_id, k.id) l.project_id, k.id, k.ref, k.title, coalesce(o.name, '') as state, v.ref as via,
    v.id = l.project_id and coalesce(l.created_by = sqlc.narg(member_id)::uuid, false) as own_link
  from linked l
  join elements k on k.id = l.risk_id and k.deleted_at is null and (k.confidential_root_id is null or conf_viewer_ok(k.confidential_root_id))
  join elements v on v.tenant_id = k.tenant_id and v.id = l.via_id
  join element_types t on t.tenant_id = k.tenant_id and t.id = k.type_id and t.key = 'risk'
  join spaces s on s.tenant_id = k.tenant_id and s.id = k.space_id
  left join options o on o.tenant_id = k.tenant_id and o.id = k.state_id
  where coalesce(o.category, '') not in ('done', 'cancelled')
  order by l.project_id, k.id, (v.id = l.project_id) desc
), ranked as (
  select f.*, row_number() over (partition by f.project_id order by f.id) as n from found f
)
select project_id::text as project_id, id::text as id, ref, title, state::text as state, via, own_link::boolean as own_link from ranked where n <= 20 order by project_id, id;

-- name: BlockingDefects :many
-- Un difetto sta sotto un epic o sotto una storia dell'epic: escono i due livelli sopra, chi conta sceglie i suoi epic.
select coalesce(e.parent_id::text, '')::text as parent_id, coalesce(p.parent_id::text, '')::text as grandparent_id from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'bug'
left join elements p on p.tenant_id = e.tenant_id and p.id = e.parent_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join options po on po.tenant_id = e.tenant_id and po.id::text = e.fields->>'priorita'
where e.deleted_at is null and not e.is_draft and coalesce(o.category, '') not in ('done', 'cancelled')
  and test_defect_severity(po.name) = 'critical'
  and e.parent_id in (select c.id from elements c where c.id = any(@epics::uuid[]) or c.parent_id = any(@epics::uuid[]));

-- name: QualityThreshold :one
select coalesce((select quality_blockers_max from project_settings), 0)::int;

-- name: SetQualityThreshold :exec
insert into project_settings (tenant_id, quality_blockers_max, updated_by) values (app_tenant(), $1, nullif(@actor::text, '')::uuid)
on conflict (tenant_id) do update set quality_blockers_max = $1, updated_at = now(), updated_by = nullif(@actor::text, '')::uuid;

-- name: OpenConditions :many
select c.id::text, c.text, o.display_name, c.due_date, coalesce(c.due_date < current_date, false)::boolean late,
       e.id::text request_id, e.ref, e.title
from approval_conditions c
join approval_requests rq on rq.tenant_id = c.tenant_id and rq.id = c.request_id
join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join members o on o.tenant_id = c.tenant_id and o.id = c.owner_id
where c.status = 'open' and rq.status not in ('cancelled', 'withdrawn')
  and e.id = any($1::uuid[]) and e.deleted_at is null
  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
order by rq.requested_at, c.ordinal;

-- name: ClosedGate :one
with mine as (
    select coalesce(w.phase_id, aw.phase_id, m.phase_id) phase_id
    from elements e
    left join ext_work_package w on w.tenant_id = e.tenant_id and w.element_id = e.id
    left join ext_plan_activity a on a.tenant_id = e.tenant_id and a.element_id = e.id
    left join ext_work_package aw on aw.tenant_id = a.tenant_id and aw.element_id = a.work_package_id
    left join ext_milestone m on m.tenant_id = e.tenant_id and m.element_id = e.id
    where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = $1)
select prev.id, prev.name, prev.gate_status, prev.project_id, coalesce(prev.gate_context, prev.name)::text as gate_context, pt.key, pe.ref from mine
join plan_phases ph on ph.id = mine.phase_id
join plan_phases prev on prev.tenant_id = ph.tenant_id and prev.project_id = ph.project_id and prev.ordinal < ph.ordinal
-- Il progetto (o la richiesta) del piano serve solo per il rimedio: se chi guarda non lo vede, il
-- cancello ferma lo stesso la voce.
left join elements pe on pe.tenant_id = ph.tenant_id and pe.id = ph.project_id
left join element_types pt on pt.tenant_id = pe.tenant_id and pt.id = pe.type_id
left join spaces sp on sp.tenant_id = pe.tenant_id and sp.id = pe.space_id
where prev.gate_enabled and prev.gate_status <> 'approved'
order by prev.ordinal limit 1;

-- name: SetTolerance :execrows
update ext_project set tolerance_days = $2, tolerance_budget_pct = $3 where element_id = $1;

-- name: InitTolerance :exec
insert into ext_project (tenant_id, element_id, tolerance_days, tolerance_budget_pct)
values (app_tenant(), $1, $2, $3);

-- name: Workflow :one
select definition from process_versions where id = $1;
