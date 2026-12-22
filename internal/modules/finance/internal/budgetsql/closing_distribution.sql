-- name: PreviousPeriodID :one
select id from budget_periods where end_date < $1 order by end_date desc limit 1;

-- name: NextPeriod :one
select id, name from budget_periods where start_date > $1 order by start_date limit 1;

-- name: AllocationPeriodID :one
select period_id from budget_allocations where id::text = $1;

-- name: RootUnitIDs :many
select id from org_units where parent_id is null and not archived order by lower(name);

-- name: ChildUnitIDs :many
select id from org_units where parent_id = $1 and not archived order by lower(name);

-- name: UnitName :one
select name from org_units where id::text = $1;

-- name: VisibleElementLabel :one
-- Chiave e titolo di un elemento, solo se chi guarda può vederlo.
select (coalesce(e.ref, '') || ' ' || e.title)::text from elements e join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where e.id::text = $1 and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()));

-- name: RankedRequestsWeight :one
-- Stima (massima, o minima in mancanza) delle richieste in graduatoria dell'unità e delle sue sotto-unità.
select coalesce(sum(coalesce(d.estimate_high_cents, d.estimate_low_cents, 0)), 0)::bigint
from ext_demand d join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
where d.requesting_unit_id in (select org_subtree(sqlc.arg(org_unit_id)::uuid)) and d.rank is not null and d.merged_into_element_id is null;

-- name: PreviousPeriodAllocated :one
-- Stanziato di un nodo equivalente nel periodo precedente (stessa unità, elemento, natura e fonte), senza i movimenti di chiusura.
select coalesce(sum(m.amount_cents), 0)::bigint from budget_allocations a2
join budget_movements m on m.tenant_id = a2.tenant_id and m.allocation_id = a2.id and m.closure_id is null
where a2.period_id::text = sqlc.arg(period_id)::text and a2.kind <> 'root'
  and a2.org_unit_id is not distinct from sqlc.narg(org_unit_id)::uuid and a2.element_id is not distinct from sqlc.narg(element_id)::uuid
  and a2.nature is not distinct from sqlc.narg(nature)::text and a2.funding_source_id is not distinct from sqlc.narg(funding_source_id)::uuid;
