-- name: FiscalYearBasics :one
select status, start_date, end_date from fiscal_years where id::text = $1;

-- name: CurrentBudgetIDs :one
-- Il budget approvato corrente (non previsione) e la previsione approvata corrente di un elemento in un esercizio.
-- Il «case when true» rende nullabili i due id per sqlc: senza versione approvata mancano.
select
  case when true then (select id from budgets where element_id = sqlc.arg(element_id)::uuid and fiscal_year_id = sqlc.arg(fiscal_year_id)::uuid and status = 'approved' and kind <> 'forecast') end as approved_id,
  case when true then (select id from budgets where element_id = sqlc.arg(element_id)::uuid and fiscal_year_id = sqlc.arg(fiscal_year_id)::uuid and status = 'approved' and kind = 'forecast') end as forecast_id;

-- name: OpenVersionExists :one
select exists (select 1 from budgets where element_id = sqlc.arg(element_id) and fiscal_year_id = sqlc.arg(fiscal_year_id) and status in ('draft','submitted')
  and (kind = 'forecast') = sqlc.arg(forecast)::bool);

-- name: DraftOf :one
select id from budgets where element_id = sqlc.arg(element_id) and fiscal_year_id = sqlc.arg(fiscal_year_id) and status = 'draft' and kind <> 'forecast' for update;

-- name: RequestBudget :one
-- Il budget dell'esercizio di una richiesta: quello approvato, altrimenti la versione che si scrive o che aspetta una firma.
select id, status, coalesce(approval_request_id::text, '')::text as approval_request_id from budgets
where element_id = sqlc.arg(element_id) and fiscal_year_id = sqlc.arg(fiscal_year_id) and kind <> 'forecast' and status in ('draft', 'submitted', 'approved')
order by (status = 'approved') desc limit 1 for update;

-- name: SetBudgetDecidedBy :exec
-- Chi ha deciso e con quale nota, quando la decisione era già stata presa per più richieste insieme.
update budgets set decision_note = sqlc.arg(note), approved_by = sqlc.narg(approved_by) where id = sqlc.arg(id);

-- name: NextBudgetVersion :one
select (coalesce(max(version), 0) + 1)::int from budgets where element_id = $1 and fiscal_year_id = $2;

-- name: BudgetAllocationID :one
select allocation_id from budgets where id = $1;

-- name: InsertBudgetDraft :exec
insert into budgets (tenant_id, id, element_id, fiscal_year_id, kind, version, status, note, based_on_id, created_by, allocation_id, allocation_auto)
values (app_tenant(), $1, $2, $3, $4, $5, 'draft', $6, $7, $8, $9, $10);

-- name: DraftForUpdate :one
select b.status, f.start_date, f.end_date from budgets b join fiscal_years f on f.tenant_id = b.tenant_id and f.id = b.fiscal_year_id
where b.id::text = $1 for update of b;

-- name: SetBudgetNote :exec
update budgets set note = $2 where id = $1;

-- name: DeleteBudget :exec
delete from budgets where id = $1;

-- name: BudgetBasePendingTransfers :one
select exists (select 1 from budget_transfers t join budget_lines l on l.tenant_id = t.tenant_id
  and (l.id = t.from_line_id or l.id = t.to_line_id) where l.budget_id = $1 and t.status = 'pending');

-- name: AllocationDeclined :one
select allocation_declined from budgets where id = $1;

-- name: AutoLinkAllocation :exec
update budgets set allocation_id = $2, allocation_auto = true where id = $1;

-- name: MarkBudgetSubmitting :exec
update budgets set submitted_at = now(), decision_note = null, approved_target_cents = null, reduction_reason = null where id = $1;

-- name: MarkBudgetSubmitted :exec
update budgets set status = 'submitted', approval_request_id = $2 where id = $1;

-- name: ApprovalSubject :one
select element_id, fiscal_year_id, kind, coalesce((select sum(amount_cents) from budget_lines where budget_id = b.id), 0)::bigint as total_cents
from budgets b where b.id = $1;

-- name: SupersedeBudgets :exec
update budgets set status = 'superseded' where element_id = $1 and fiscal_year_id = $2 and status = 'approved'
  and (kind = 'forecast') = (sqlc.arg(kind)::text = 'forecast') and id <> $3;

-- name: MarkBudgetApproved :exec
update budgets set status = 'approved', approved_by = $2, approved_at = now() where id = $1;

-- name: SubmittedBudgetByRequest :one
select id from budgets where approval_request_id = sqlc.arg(request_id)::uuid and status = 'submitted' for update;

-- name: ReturnBudgetToDraft :exec
update budgets set status = 'draft', decision_note = $2, approved_target_cents = null, reduction_reason = null where id = $1;

-- name: BudgetByRequest :one
select id from budgets where approval_request_id = sqlc.arg(request_id)::uuid;

-- name: PreviousBudgetID :one
select id from budgets where element_id = sqlc.arg(element_id) and fiscal_year_id = sqlc.arg(fiscal_year_id) and id <> sqlc.arg(budget_id)
  and status in ('approved', 'superseded', 'released') and (kind = 'forecast') = (sqlc.arg(kind)::text = 'forecast') and version < sqlc.arg(version)::int
order by version desc limit 1;

-- name: WorkPeople :many
-- La richiesta e i progetti dello stesso lavoro, ancora aperti, con chi li ha aperti.
select e.id::text as id, t.key as type_key, e.reporter_id
from finance_work(sqlc.arg(element_id)::uuid) w(id)
join elements e on e.id = w.id and e.deleted_at is null
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key in ('business_request', 'project')
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where coalesce(o.category, '') not in ('done', 'cancelled')
order by t.key, e.id;
