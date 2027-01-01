-- name: HasBudget :one
-- C'è un budget, anche non ancora approvato, del progetto o della richiesta che gli passa i soldi.
with own as (select sqlc.arg(project_id)::uuid as id union select r.request_id from project_requests r where r.project_id = sqlc.arg(project_id)::uuid and r.carries_request_scope)
select exists (select 1 from budgets b where b.element_id in (select id from own) and b.kind <> 'forecast' and b.status not in ('superseded', 'released'))::boolean as found;

-- name: InForce :one
-- Quanto ha il progetto in tutto: i budget approvati, suoi e della richiesta, e ciò che gli è promesso per gli anni dopo.
with own as (select sqlc.arg(project_id)::uuid as id union select r.request_id from project_requests r where r.project_id = sqlc.arg(project_id)::uuid and r.carries_request_scope)
select exists (select 1 from budgets b where b.element_id in (select id from own) and b.kind <> 'forecast' and b.status = 'approved')::boolean as found,
  (coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budget_lines l join budgets b on b.tenant_id = l.tenant_id and b.id = l.budget_id
      where b.element_id in (select id from own) and b.status = 'approved' and b.kind <> 'forecast'), 0)
    + coalesce((select sum(p.amount_cents) from open_budget_promises p where p.element_id in (select id from own)), 0))::bigint as cents;

-- name: TargetBudget :one
-- Il budget approvato da rivedere: quello dell'anno in corso o, se non c'è, del più recente ancora aperto; a parità, di chi ha
-- fatto la domanda.
with own as (select sqlc.arg(project_id)::uuid as id union select r.request_id from project_requests r where r.project_id = sqlc.arg(project_id)::uuid and r.carries_request_scope)
select b.id, b.element_id, b.fiscal_year_id, (f.status = 'closed')::boolean as closed
from budgets b join fiscal_years f on f.tenant_id = b.tenant_id and f.id = b.fiscal_year_id
where b.element_id in (select id from own) and b.kind <> 'forecast' and b.status = 'approved'
order by f.status = 'closed', (current_date between f.start_date and f.end_date) desc, f.start_date desc, (b.element_id = sqlc.arg(prefer)::uuid) desc
limit 1;

-- name: CarriesRequest :one
select exists (select 1 from project_requests where project_id = sqlc.arg(project_id)::uuid and request_id = sqlc.arg(request_id)::uuid and carries_request_scope)::boolean as found;

-- name: DropStaleDraft :execrows
-- La bozza lasciata da una domanda già respinta o ritirata non deve fermare quella nuova.
delete from budgets b where b.element_id = sqlc.arg(element_id) and b.fiscal_year_id = sqlc.arg(fiscal_year_id) and b.status = 'draft' and b.kind = 'revised'
  and exists (select 1 from budget_asks a where a.budget_id = b.id and a.status in ('rejected', 'withdrawn'));

-- name: DropDraft :exec
delete from budgets where id = $1 and status = 'draft';

-- name: PreparedBy :exec
-- La versione la prepara chi la invia: chi aveva solo chiesto i soldi è un'altra persona, e se tocca a lui può firmarla.
update budgets set created_by = sqlc.narg(member_id) where id = sqlc.arg(id);

-- name: AddIncrease :exec
-- L'aumento resta una voce a sé, sulla categoria che pesa di più: chi firma vede che cosa si aggiunge.
insert into budget_lines (tenant_id, id, budget_id, cost_category_id, org_unit_id, funding_source_id, amount_cents, currency, note)
select l.tenant_id, sqlc.arg(id)::uuid, l.budget_id, l.cost_category_id, l.org_unit_id, l.funding_source_id, sqlc.arg(cents)::bigint, l.currency, nullif(left(sqlc.arg(note)::text, 500), '')
from budget_lines l where l.budget_id = sqlc.arg(budget_id) order by l.amount_cents desc, l.id limit 1;

-- name: BudgetTotal :one
select b.status, b.approval_request_id, b.created_by, coalesce(b.reduction_reason, '')::text as reduction_reason, (coalesce((select sum(l.amount_cents) from budget_lines l where l.budget_id = b.id), 0)
  + coalesce((select sum(y.amount_cents) from budget_lines l join budget_line_years y on y.line_id = l.id where l.budget_id = b.id), 0))::bigint as cents
from budgets b where b.id = $1;

-- name: Category :one
select coalesce(o.category, '')::text as category from elements e left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id where e.id = $1;
