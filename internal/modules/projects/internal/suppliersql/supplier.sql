-- name: SupplierStats :many
select w.element_id::text, w.supplier_updates, coalesce(w.contract_amount_cents, (select ic.annual_cost_cents from ict_contracts ic where ic.tenant_id = w.tenant_id and ic.id = w.contract_id)),
coalesce((select jsonb_agg(jsonb_build_object('Percent', c.percent::float8, 'Amount', c.amount_cents) order by c.number)
  from ext_progress_claim c join elements ce on ce.tenant_id = c.tenant_id and ce.id = c.element_id and ce.deleted_at is null and (ce.confidential_root_id is null or conf_viewer_ok(ce.confidential_root_id))
  where c.work_package_id = w.element_id and c.status = 'accepted'), '[]'::jsonb) as claims,
(select count(*) from ext_progress_claim c join elements ce on ce.tenant_id = c.tenant_id and ce.id = c.element_id and ce.deleted_at is null and (ce.confidential_root_id is null or conf_viewer_ok(ce.confidential_root_id))
  where c.work_package_id = w.element_id and c.status = 'submitted') as pending,
(select count(*) from ext_deliverable d join elements de on de.tenant_id = d.tenant_id and de.id = d.element_id and de.deleted_at is null and (de.confidential_root_id is null or conf_viewer_ok(de.confidential_root_id))
  where d.work_package_id = w.element_id and d.status <> 'cancelled') as deliverables,
(select count(*) from ext_deliverable d join elements de on de.tenant_id = d.tenant_id and de.id = d.element_id and de.deleted_at is null and (de.confidential_root_id is null or conf_viewer_ok(de.confidential_root_id))
  where d.work_package_id = w.element_id and d.status = 'accepted') as accepted
from ext_work_package w where w.project_id = any(sqlc.arg(project_ids)::uuid[]) and w.delivery_mode = 'supplier';

-- name: SupplierRights :one
select supplier_updates, delivery_mode from ext_work_package where element_id = $1;

-- name: DeliveryMode :one
select delivery_mode from ext_work_package where element_id = $1;

-- name: SupplierContract :one
select w.delivery_mode, w.supplier_id, su.title, w.supplier_updates, w.contract_ref, w.contract_amount_cents, w.contract_currency,
ic.id as contract_id, ic.reference, ic.provider_element_id, pe.title as provider, ic.service_type, ic.start_date::timestamptz, ic.end_date::timestamptz, ic.annual_cost_cents, ic.currency
from ext_work_package w left join elements su on su.tenant_id = w.tenant_id and su.id = w.supplier_id and su.deleted_at is null and (su.confidential_root_id is null or conf_viewer_ok(su.confidential_root_id))
left join ict_contracts ic on ic.tenant_id = w.tenant_id and ic.id = w.contract_id
left join elements pe on (pe.confidential_root_id is null or conf_viewer_ok(pe.confidential_root_id)) and pe.tenant_id = ic.tenant_id and pe.id = ic.provider_element_id
where w.element_id = $1;

-- name: Contacts :many
select m.id::text, m.display_name, m.status = 'invited' as invited from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = $2
join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
where sh.element_id = $1 order by m.display_name;

-- name: Claims :many
select e.id::text, e.ref::text as ref, c.number, c.period_end,
c.percent, c.amount_cents, c.status, coalesce(o.name, '') as state, c.note, sm.display_name as submitted_by,
to_char(e.created_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') as submitted_at, dm.display_name as decided_by,
coalesce(to_char(c.decided_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), null) as decided_at, c.decision_note,
rm.display_name as revoked_by, coalesce(to_char(c.revoked_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), null) as revoked_at, c.revoke_note
from ext_progress_claim c
join elements e on e.tenant_id = c.tenant_id and e.id = c.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join members sm on sm.tenant_id = c.tenant_id and sm.id = c.submitted_by
left join members dm on dm.tenant_id = c.tenant_id and dm.id = c.decided_by
left join members rm on rm.tenant_id = c.tenant_id and rm.id = c.revoked_by
where c.work_package_id = $1 order by c.number;

-- name: Deliverables :many
select e.id::text, e.ref::text as ref, e.title, d.status, coalesce(o.name, '') as state, e.due_at,
d.milestone_id, me.title as milestone, dm.display_name as delivered_by, coalesce(to_char(d.delivered_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), null) as delivered_at,
d.delivery_note, cm.display_name as decided_by, coalesce(to_char(d.decided_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), null) as decided_at, d.decision_note,
rm.display_name as revoked_by, coalesce(to_char(d.revoked_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), null) as revoked_at, d.revoke_note
from ext_deliverable d
join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join elements me on me.tenant_id = d.tenant_id and me.id = d.milestone_id and me.deleted_at is null and (me.confidential_root_id is null or conf_viewer_ok(me.confidential_root_id))
left join members dm on dm.tenant_id = d.tenant_id and dm.id = d.delivered_by
left join members cm on cm.tenant_id = d.tenant_id and cm.id = d.decided_by
left join members rm on rm.tenant_id = d.tenant_id and rm.id = d.revoked_by
where d.work_package_id = $1 order by e.due_at nulls last, e.number;

-- name: UpdateSupplier :exec
update ext_work_package set
supplier_updates = coalesce(sqlc.narg(supplier_updates), supplier_updates),
contract_ref = case when sqlc.narg(contract_ref)::text is null then contract_ref else nullif(sqlc.narg(contract_ref), '') end,
contract_amount_cents = case when sqlc.arg(clear_amount) then null else coalesce(sqlc.narg(contract_amount_cents), contract_amount_cents) end,
contract_currency = coalesce(sqlc.narg(contract_currency), contract_currency)
where element_id = sqlc.arg(element_id);

-- name: ClearContract :exec
update ext_work_package set contract_id = null where element_id = $1;

-- name: ProviderID :one
select provider_element_id::text from ict_contracts where id = $1;

-- name: SupplierID :one
select supplier_id from ext_work_package where element_id = $1;

-- name: SetContract :exec
update ext_work_package set contract_id = $2, supplier_id = coalesce(supplier_id, $3) where element_id = $1;

-- name: ContractOptions :many
select c.id::text, c.reference, c.provider_element_id::text, pe.title, c.service_type,
c.start_date::timestamptz, c.end_date::timestamptz
from ict_contracts c
join elements pe on pe.tenant_id = c.tenant_id and pe.id = c.provider_element_id and pe.deleted_at is null and (pe.confidential_root_id is null or conf_viewer_ok(pe.confidential_root_id))
join ext_work_package w on w.tenant_id = c.tenant_id and w.element_id = $1
where w.supplier_id is null or w.supplier_id = c.provider_element_id
order by pe.title, c.end_date desc nulls first, c.reference limit 300;
