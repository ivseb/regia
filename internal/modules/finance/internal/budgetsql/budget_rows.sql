-- name: ListBudgets :many
-- Il «case when true» rende nullabile approved_by per sqlc: manca se nessuno ha approvato e il membro è assente.
-- Le versioni del budget con filtri facoltativi (stringa vuota = nessun filtro). Con masked le voci di una richiesta
-- riservata che chi guarda non vede restano negli importi ma senza chiave, titolo e testi liberi.
select b.id, (case when (not sqlc.arg(masked)::bool or (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))) then b.element_id::text else '' end)::text as element_id, (case when (not sqlc.arg(masked)::bool or (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))) then coalesce(e.ref, '') else '' end)::text as element_key, (case when (not sqlc.arg(masked)::bool or (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))) then e.title else '' end)::text as element_title,
  (not (not sqlc.arg(masked)::bool or (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))))::bool as restricted, b.fiscal_year_id, f.name as fiscal_year, b.kind, b.version, b.status,
  (case when (not sqlc.arg(masked)::bool or (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))) then b.note else '' end)::text as note, case when (not sqlc.arg(masked)::bool or (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))) then b.decision_note end as decision_note, b.based_on_id,
  coalesce((select sum(l.amount_cents) from budget_lines l where l.tenant_id = b.tenant_id and l.budget_id = b.id), 0)::bigint as total_cents,
  coalesce((select sum(y.amount_cents) from budget_lines l join budget_line_years y on y.tenant_id = l.tenant_id and y.line_id = l.id where l.tenant_id = b.tenant_id and l.budget_id = b.id), 0)::bigint as later_cents,
  coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budget_lines l where l.tenant_id = b.tenant_id and l.budget_id = b.id), 0)::bigint as effective_cents,
  coalesce((select sum(l.returned_cents) from budget_lines l where l.tenant_id = b.tenant_id and l.budget_id = b.id), 0)::bigint as returned_cents,
  b.approval_request_id, ar.status as approval_status,
  case when true then coalesce((select gb.name from approval_steps st join governance_bodies gb on gb.tenant_id = st.tenant_id and gb.id = st.approver_body_id
            where st.tenant_id = b.tenant_id and st.request_id = b.approval_request_id and st.decision in ('approved', 'approved_with_conditions')
              and st.decided_at = (select max(x.decided_at) from approval_steps x where x.tenant_id = st.tenant_id and x.request_id = st.request_id
                                     and x.decision in ('approved', 'approved_with_conditions'))
            limit 1), m.display_name) end as approved_by, b.approved_at, b.submitted_at, b.created_at,
  exists (select 1 from budget_transfers t join budget_lines l on l.tenant_id = t.tenant_id and (l.id = t.from_line_id or l.id = t.to_line_id)
          where l.budget_id = b.id and t.status = 'pending') as pending_transfer,
  b.allocation_id, b.allocation_auto,
  case when b.status = 'draft' then case ar.status when 'rejected' then 'rejected' when 'deferred' then 'deferred' when 'cancelled' then 'withdrawn' end end as last_outcome,
  b.presented_cents, case when b.status = 'submitted' then b.approved_target_cents end as approved_target_cents,
  case when (not sqlc.arg(masked)::bool or (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))) then b.reduction_reason end as reduction_reason
from budgets b
join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join fiscal_years f on f.tenant_id = b.tenant_id and f.id = b.fiscal_year_id
left join approval_requests ar on ar.tenant_id = b.tenant_id and ar.id = b.approval_request_id
left join members m on m.tenant_id = b.tenant_id and m.id = b.approved_by
where e.deleted_at is null and (sqlc.arg(fiscal_year_id)::text = '' or b.fiscal_year_id::text = sqlc.arg(fiscal_year_id)::text)
  and (sqlc.arg(element_id)::text = '' or b.element_id::text = sqlc.arg(element_id)::text)
  and (not sqlc.arg(current_only)::bool or b.status not in ('superseded', 'released'))
order by f.start_date desc, e.number, b.version desc limit 1000;

-- name: GetBudget :one
-- Stesse colonne di ListBudgets: la conversione tra le due righe resta una sola.
select b.id, (case when (not sqlc.arg(masked)::bool or (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))) then b.element_id::text else '' end)::text as element_id, (case when (not sqlc.arg(masked)::bool or (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))) then coalesce(e.ref, '') else '' end)::text as element_key, (case when (not sqlc.arg(masked)::bool or (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))) then e.title else '' end)::text as element_title,
  (not (not sqlc.arg(masked)::bool or (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))))::bool as restricted, b.fiscal_year_id, f.name as fiscal_year, b.kind, b.version, b.status,
  (case when (not sqlc.arg(masked)::bool or (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))) then b.note else '' end)::text as note, case when (not sqlc.arg(masked)::bool or (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))) then b.decision_note end as decision_note, b.based_on_id,
  coalesce((select sum(l.amount_cents) from budget_lines l where l.tenant_id = b.tenant_id and l.budget_id = b.id), 0)::bigint as total_cents,
  coalesce((select sum(y.amount_cents) from budget_lines l join budget_line_years y on y.tenant_id = l.tenant_id and y.line_id = l.id where l.tenant_id = b.tenant_id and l.budget_id = b.id), 0)::bigint as later_cents,
  coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budget_lines l where l.tenant_id = b.tenant_id and l.budget_id = b.id), 0)::bigint as effective_cents,
  coalesce((select sum(l.returned_cents) from budget_lines l where l.tenant_id = b.tenant_id and l.budget_id = b.id), 0)::bigint as returned_cents,
  b.approval_request_id, ar.status as approval_status,
  case when true then coalesce((select gb.name from approval_steps st join governance_bodies gb on gb.tenant_id = st.tenant_id and gb.id = st.approver_body_id
            where st.tenant_id = b.tenant_id and st.request_id = b.approval_request_id and st.decision in ('approved', 'approved_with_conditions')
              and st.decided_at = (select max(x.decided_at) from approval_steps x where x.tenant_id = st.tenant_id and x.request_id = st.request_id
                                     and x.decision in ('approved', 'approved_with_conditions'))
            limit 1), m.display_name) end as approved_by, b.approved_at, b.submitted_at, b.created_at,
  exists (select 1 from budget_transfers t join budget_lines l on l.tenant_id = t.tenant_id and (l.id = t.from_line_id or l.id = t.to_line_id)
          where l.budget_id = b.id and t.status = 'pending') as pending_transfer,
  b.allocation_id, b.allocation_auto,
  case when b.status = 'draft' then case ar.status when 'rejected' then 'rejected' when 'deferred' then 'deferred' when 'cancelled' then 'withdrawn' end end as last_outcome,
  b.presented_cents, case when b.status = 'submitted' then b.approved_target_cents end as approved_target_cents,
  case when (not sqlc.arg(masked)::bool or (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))) then b.reduction_reason end as reduction_reason
from budgets b
join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join fiscal_years f on f.tenant_id = b.tenant_id and f.id = b.fiscal_year_id
left join approval_requests ar on ar.tenant_id = b.tenant_id and ar.id = b.approval_request_id
left join members m on m.tenant_id = b.tenant_id and m.id = b.approved_by
where b.id = sqlc.arg(budget_id);
