-- I work package ancora aperti di un progetto; quelli che chi guarda non vede restano senza codice.
-- name: OpenPackages :many
select (case when e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) then coalesce(e.ref, '') else '' end)::text as key
from ext_work_package w
join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null and not e.is_draft
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where w.project_id = $1 and coalesce(o.category, '') not in ('done', 'cancelled')
order by e.created_at, e.id;

-- Tra gli elementi indicati, quelli ancora aperti che chi guarda vede, con la loro fase.
-- name: OpenAmong :many
select e.ref::text as key, o.name::text as state
from elements e join options o on o.tenant_id = e.tenant_id and o.id = e.state_id and o.category not in ('done', 'cancelled')
where e.id = any(@ids::uuid[]) and e.deleted_at is null and e.ref is not null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
order by e.created_at, e.id;
