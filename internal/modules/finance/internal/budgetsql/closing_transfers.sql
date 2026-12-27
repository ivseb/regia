-- name: ListAllocationTransfers :many
-- Trasferimenti tra stanziamenti di un periodo (tutti se period_id è vuoto). Se un lato è di una richiesta riservata che
-- chi guarda non vede, il suo nome e i testi liberi del trasferimento non escono; restricted_label è il nome che si legge al suo posto.
select t.id, t.period_id, t.from_allocation_id, t.to_allocation_id,
  case when true then (select coalesce(u.name, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))
        then nullif(coalesce(e.ref, '') || ' ' || coalesce(e.title, ''), ' ') else sqlc.arg(restricted_label)::text end, a.name) from budget_allocations a
    left join org_units u on u.tenant_id = a.tenant_id and u.id = a.org_unit_id
    left join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
    where a.id = t.from_allocation_id) end as from_label,
  case when true then (select coalesce(u.name, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))
        then nullif(coalesce(e.ref, '') || ' ' || coalesce(e.title, ''), ' ') else sqlc.arg(restricted_label)::text end, a.name) from budget_allocations a
    left join org_units u on u.tenant_id = a.tenant_id and u.id = a.org_unit_id
    left join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
    where a.id = t.to_allocation_id) end as to_label,
  t.amount_cents,
  (case when not exists (select 1 from budget_allocations a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
     where a.id in (t.from_allocation_id, t.to_allocation_id) and not (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())))
   then t.reason else '' end)::text as reason, t.status, t.approval_kind, t.approver_member_id, t.approval_request_id,
  (select ae.ref from approval_requests rq join elements ae on ae.tenant_id = rq.tenant_id and ae.id = rq.element_id and ae.deleted_at is null
     and (ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))
     where rq.tenant_id = t.tenant_id and rq.id = t.approval_request_id) as approval_element,
  cm.display_name as created_by, t.created_at, t.decided_at,
  case when not exists (select 1 from budget_allocations a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
     where a.id in (t.from_allocation_id, t.to_allocation_id) and not (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())))
   then t.decision_note end as decision_note
from allocation_transfers t left join members cm on cm.tenant_id = t.tenant_id and cm.id = t.created_by
where (sqlc.arg(period_id)::text = '' or t.period_id::text = sqlc.arg(period_id)::text) order by t.created_at desc limit 500;

-- name: UnitManager :one
select manager_id from org_units where id::text = $1;

-- name: TransferAnchorElement :one
select e.id, e.type_id, t.key from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id where e.id::text = $1;

-- name: PendingAllocationOutflow :one
select coalesce(sum(amount_cents), 0)::bigint from allocation_transfers where from_allocation_id = $1 and status = 'pending';

-- name: InsertAllocationTransfer :exec
insert into allocation_transfers (tenant_id, id, period_id, from_allocation_id, to_allocation_id, amount_cents, reason, approval_kind, approver_member_id, created_by)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: SetAllocationTransferApproval :exec
update allocation_transfers set approval_request_id = $2 where id = $1;

-- name: ElementVisibleTo :one
-- Se il membro indicato vede l'elemento, con il suo nome per esteso.
select conf_can_see(e.confidential_root_id, sqlc.arg(member_id)::uuid) as sees, (coalesce(e.ref, '') || ' ' || e.title)::text as name
from elements e where e.id::text = sqlc.arg(element_id)::text;

-- name: AllocationTransferForUpdate :one
select period_id, from_allocation_id, to_allocation_id, amount_cents, status, approval_request_id from allocation_transfers where id = $1 for update;

-- name: DecideAllocationTransfer :exec
update allocation_transfers set status = $2, decided_by = $3, decided_at = now(), decision_note = $4 where id = $1;

-- name: PendingAllocationTransferByRequest :one
select id from allocation_transfers where approval_request_id = sqlc.arg(request_id)::uuid and status = 'pending' for update;

-- Chi può decidere una richiesta di altri soldi rivolta alla finanza: chi ha il permesso di suo o con un gruppo.
-- name: MembersWithPermission :many
select distinct m.id::text from members m
where m.status = 'active' and exists (
	select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
	where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
	  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id) and sqlc.arg(permission)::text = any(ro.permissions));
