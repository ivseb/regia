-- name: ListBudgetTransfers :many
-- Trasferimenti tra righe di budget; se un lato è di una richiesta riservata che chi guarda non vede, il suo nome e i testi liberi non escono.
select t.id, t.from_line_id, t.to_line_id,
  (case when (fe.confidential_root_id is null or conf_viewer_ok(fe.confidential_root_id) or conf_shared_ok(fe.shared_read, conf_viewer())) then coalesce(fe.ref, '') else '' end)::text as from_element,
  (case when (te.confidential_root_id is null or conf_viewer_ok(te.confidential_root_id) or conf_shared_ok(te.shared_read, conf_viewer())) then coalesce(te.ref, '') else '' end)::text as to_element,
  (not (fe.confidential_root_id is null or conf_viewer_ok(fe.confidential_root_id) or conf_shared_ok(fe.shared_read, conf_viewer())))::bool as from_restricted, (not (te.confidential_root_id is null or conf_viewer_ok(te.confidential_root_id) or conf_shared_ok(te.shared_read, conf_viewer())))::bool as to_restricted,
  fc.name as from_category, tc.name as to_category, fy.name as fiscal_year, t.amount_cents,
  (case when (fe.confidential_root_id is null or conf_viewer_ok(fe.confidential_root_id) or conf_shared_ok(fe.shared_read, conf_viewer())) and (te.confidential_root_id is null or conf_viewer_ok(te.confidential_root_id) or conf_shared_ok(te.shared_read, conf_viewer())) then t.reason else '' end)::text as reason, t.status, t.approval_request_id,
  cm.display_name as created_by, t.created_at, dm.display_name as decided_by, t.decided_at,
  case when (fe.confidential_root_id is null or conf_viewer_ok(fe.confidential_root_id) or conf_shared_ok(fe.shared_read, conf_viewer())) and (te.confidential_root_id is null or conf_viewer_ok(te.confidential_root_id) or conf_shared_ok(te.shared_read, conf_viewer())) then t.decision_note end as decision_note
from budget_transfers t
join budget_lines fl on fl.tenant_id = t.tenant_id and fl.id = t.from_line_id
join budget_lines tl on tl.tenant_id = t.tenant_id and tl.id = t.to_line_id
join budgets fb on fb.tenant_id = t.tenant_id and fb.id = fl.budget_id
join budgets tb on tb.tenant_id = t.tenant_id and tb.id = tl.budget_id
join elements fe on fe.tenant_id = t.tenant_id and fe.id = fb.element_id
join spaces fs on fs.tenant_id = t.tenant_id and fs.id = fe.space_id
join elements te on te.tenant_id = t.tenant_id and te.id = tb.element_id
join spaces ts on ts.tenant_id = t.tenant_id and ts.id = te.space_id
join cost_categories fc on fc.tenant_id = t.tenant_id and fc.id = fl.cost_category_id
join cost_categories tc on tc.tenant_id = t.tenant_id and tc.id = tl.cost_category_id
join fiscal_years fy on fy.tenant_id = t.tenant_id and fy.id = fb.fiscal_year_id
left join members cm on cm.tenant_id = t.tenant_id and cm.id = t.created_by
left join members dm on dm.tenant_id = t.tenant_id and dm.id = t.decided_by
where sqlc.arg(fiscal_year_id)::text = '' or fb.fiscal_year_id::text = sqlc.arg(fiscal_year_id)::text
order by t.created_at desc limit 500;

-- name: LockTransferLine :one
-- La riga deve stare in una versione approvata corrente (non una previsione); disponibile = effettivo meno le uscite in attesa.
-- Un lavoro finito non ha più niente da dare: ciò che non ha usato è già dell'area.
select b.id, b.allocation_id, b.element_id, b.fiscal_year_id, b.status, b.kind,
  (case when b.settled_at is not null then 0 else budget_line_effective(l.id, l.amount_cents) end
    - coalesce((select sum(t.amount_cents) from budget_transfers t where t.from_line_id = l.id and t.status = 'pending'), 0))::bigint as available
from budget_lines l join budgets b on b.tenant_id = l.tenant_id and b.id = l.budget_id where l.id::text = $1 for update of l;

-- name: InsertBudgetTransfer :exec
insert into budget_transfers (tenant_id, id, from_line_id, to_line_id, amount_cents, reason, status, created_by)
values (app_tenant(), $1, $2, $3, $4, $5, 'pending', $6);

-- name: SetBudgetTransferApproval :exec
update budget_transfers set approval_request_id = $2 where id = $1;

-- name: BudgetTransferLines :one
select from_line_id::text as from_line, to_line_id::text as to_line, amount_cents from budget_transfers where id = $1 and from_line_id is not null and to_line_id is not null;

-- name: DecideBudgetTransfer :exec
update budget_transfers set status = $2, decided_by = $3, decided_at = now(), decision_note = $4 where id = $1;

-- name: BudgetTransferElement :one
select b.element_id from budget_transfers t
join budget_lines l on l.tenant_id = t.tenant_id and l.id = coalesce(t.to_line_id, t.from_line_id)
join budgets b on b.tenant_id = l.tenant_id and b.id = l.budget_id where t.id = $1;

-- name: PendingBudgetTransferByRequest :one
select id from budget_transfers where approval_request_id = sqlc.arg(request_id)::uuid and status = 'pending' for update;

-- name: CancelBudgetTransfers :many
update budget_transfers set status = 'cancelled', decided_by = $2, decided_at = now(), decision_note = $3
where approval_request_id = $1 and status = 'pending' returning id;

-- name: CancelAllocationTransfers :many
update allocation_transfers set status = 'cancelled', decided_by = $2, decided_at = now(), decision_note = $3
where approval_request_id = $1 and status = 'pending' returning id;

-- name: TransferLineElement :one
select b.element_id from budget_lines l join budgets b on b.tenant_id = l.tenant_id and b.id = l.budget_id where l.id::text = $1;
