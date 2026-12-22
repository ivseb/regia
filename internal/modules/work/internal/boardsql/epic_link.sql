-- name: EpicParent :one
select p.id as parent_id, p.ref as parent_ref, t.key as parent_type from elements e
left join elements p on p.tenant_id = e.tenant_id and p.id = e.parent_id and p.deleted_at is null
left join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
where e.id = sqlc.arg(id);

-- name: WorkPackageOfImpact :one
select e.id, e.ref::text as ref from ext_work_package x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null
where x.impact_id = sqlc.arg(impact_id)::uuid order by e.number limit 1;

-- name: EpicLinkFacts :one
select x.delivery_mode, (w.confidential_root_id is not null or e.confidential_root_id is not null)::boolean as confidential
from ext_work_package x join elements w on w.id = x.element_id, elements e
where x.element_id = sqlc.arg(work_package_id) and e.id = sqlc.arg(epic_id);

-- name: SetElementParent :exec
update elements set parent_id = sqlc.narg(parent_id), version = version + 1, updated_by = sqlc.narg(updated_by) where id = sqlc.arg(id);

-- name: CancelEpicAssignments :exec
update assignments set status = 'cancelled', delivery_element_id = null
where element_id = sqlc.arg(element_id) and delivery_element_id = sqlc.arg(epic_id) and status not in ('rejected', 'cancelled');
