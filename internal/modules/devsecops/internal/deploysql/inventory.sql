-- name: ServiceNameExists :one
select exists (select 1 from services where lower(name) = lower($1));

-- name: RestoreInventoryService :one
with prima as (select archived_at is not null and archived_by_inventory as torna from services where id::text = sqlc.arg(id)::text for update)
update services sv set inventory_source = sqlc.arg(source),
	archived_at = case when prima.torna then null else sv.archived_at end,
	archived_note = case when prima.torna then null else sv.archived_note end,
	archived_by_inventory = case when prima.torna then false else sv.archived_by_inventory end
from prima where sv.id::text = sqlc.arg(id)::text returning prima.torna::boolean as restored;

-- name: InventoryServicesActive :many
select id::text as id, name from services where inventory_source = $1 and archived_at is null order by name for update;

-- name: ArchiveInventoryService :exec
update services set archived_at = now(), archived_note = $2, archived_by_inventory = true where id::text = $1;

-- name: ServiceManuallyMapped :one
select exists (select 1 from services where lower(name) = lower($1) and mapping_source = 'manual');

-- name: MarkInventoryApplication :exec
update ext_application set inventory_source = $2, lifecycle = 'run' where element_id = $1;

-- name: RetireInventoryApplications :many
update ext_application a set lifecycle = 'retired' from elements e
where e.tenant_id = a.tenant_id and e.id = a.element_id and e.deleted_at is null and a.inventory_source = $1 and coalesce(a.lifecycle, '') <> 'retired'
  and not exists (select 1 from services sv where sv.tenant_id = a.tenant_id and sv.application_element_id = a.element_id and sv.archived_at is null)
returning e.id::text as id, e.title;

-- name: RestoreInventoryApplications :many
update ext_application a set lifecycle = 'run' from elements e
where e.tenant_id = a.tenant_id and e.id = a.element_id and e.deleted_at is null and a.inventory_source = $1 and a.lifecycle = 'retired'
  and exists (select 1 from services sv where sv.tenant_id = a.tenant_id and sv.application_element_id = a.element_id and sv.archived_at is null)
returning e.id::text as id, e.title;
