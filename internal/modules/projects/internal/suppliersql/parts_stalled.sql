-- name: HeldParts :many
with first_gate as (
	select tenant_id, project_id, ordinal, id, name, gate_status, coalesce(gate_context, name) as gate_context from plan_phases
	where project_id=$1 and gate_enabled and gate_status <> 'approved' order by ordinal limit 1
)
select min(e.id::text) as id,coalesce(o.category,''),g.name,g.gate_status,g.id as phase_id,g.gate_context::text as gate_context,count(*)
from first_gate g
join plan_phases ph on ph.tenant_id=g.tenant_id and ph.project_id=g.project_id and ph.ordinal>g.ordinal
join ext_work_package w on w.tenant_id=ph.tenant_id and w.phase_id=ph.id and w.project_id=ph.project_id
join elements e on e.tenant_id=w.tenant_id and e.id=w.element_id and e.deleted_at is null
	and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id=e.tenant_id and o.id=e.state_id
where coalesce(o.category,'') not in ('done','cancelled')
group by e.process_version_id,e.state_id,o.category,g.name,g.gate_status,g.id,g.gate_context;
