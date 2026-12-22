-- name: GroupCycles :many
select s.id::text as id, s.name, count(*)::int as open_items, coalesce(array_agg(distinct m.display_name order by m.display_name) filter (where m.id is not null), '{}')::text[] as assignees
from test_sets s
join test_set_items i on i.tenant_id = s.tenant_id and i.test_set_id = s.id
left join members m on m.tenant_id = i.tenant_id and m.id = i.assignee_id
where s.origin = 'native' and s.status = 'open' and i.status in ('no_run', 'not_completed', 'blocked')
  and i.assignee_id is distinct from sqlc.arg(member_id)::uuid and not (s.id::text = any(sqlc.arg(mine)::text[]))
  and (exists (select 1 from test_set_items x where x.assignee_id = sqlc.arg(member_id))
    or exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
      where ro.key = 'tester' and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, sqlc.arg(member_id))))
  and (i.assignee_id is null or exists (select 1 from group_members gm where gm.member_id = i.assignee_id and gm.group_id in (select member_groups(sqlc.arg(member_id)))))
group by s.id, s.name, s.starts_on order by s.starts_on nulls last, s.name limit 20;

-- name: StalledGates :many
select ph.id::text as id, p.id::text as project_id, p.ref, p.title, ph.name as phase
from plan_phases ph
join elements p on p.tenant_id = ph.tenant_id and p.id = ph.project_id and p.deleted_at is null and p.resolved_at is null
	and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id and t.key = 'project'
where ph.gate_enabled and ph.gate_status in ('open', 'rejected')
  and ph.ordinal = (select min(x.ordinal) from plan_phases x where x.project_id = p.id and x.gate_enabled and x.gate_status <> 'approved')
  and exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'project_manager'
	where sh.element_id = p.id and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)))
  and (ph.gate_status = 'rejected' or exists (select 1 from ext_deliverable dl where dl.plan_phase_id = ph.id and dl.internal and not dl.no_longer_required)
	or exists (select 1 from ext_work_package w where w.phase_id = ph.id))
  and not exists (select 1 from (select element_id, phase_id from ext_work_package union all select element_id, phase_id from ext_milestone) v
	join elements e on e.id = v.element_id and e.deleted_at is null join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
	where v.phase_id = ph.id and o.category not in ('done', 'cancelled'))
order by p.ref limit 20;

-- name: PlannedReleaseCounts :one
select count(*)::int as planned, (count(*) filter (where planned_for < current_date))::int as late
from release_plans where status = 'planned';

-- name: BornEpics :many
select e.ref, e.title, s.name as board from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.id = any(sqlc.arg(ids)::uuid[]) and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
order by e.created_at desc;
