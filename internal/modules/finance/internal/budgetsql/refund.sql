-- name: ElementNodes :many
-- Nodi «element» non archiviati degli elementi indicati, in ordine di periodo.
select a.id, a.period_id from budget_allocations a
join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id
where a.kind = 'element' and not a.archived and a.element_id::text = any(sqlc.arg(element_ids)::text[])
order by p.start_date, a.id;

-- name: ElementKeyIfVisible :one
select (case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then coalesce(e.ref, '') else '' end)::text
from elements e where e.id = $1;

-- name: UnlinkElementBudgets :exec
update budgets set allocation_id = null, allocation_auto = false, allocation_declined = true
where status <> 'superseded' and allocation_id in (select id from budget_allocations where kind = 'element' and element_id::text = any(sqlc.arg(element_ids)::text[]));

-- name: InsertProjectReturn :exec
insert into project_budget_returns (tenant_id, id, project_id, return_id, batch_id, reason, total_cents, lines, created_by)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8);

-- name: ProjectReturns :many
select id, return_id, batch_id, reason, total_cents, lines, created_at
from project_budget_returns where project_id::text = $1 order by created_at desc;

-- La categoria della fase in cui è un elemento e di quella, dello stesso processo, da cui arriva.
-- name: PhaseCategories :one
select coalesce(o.category, '')::text as now_category,
       coalesce((select p.category from options p where p.option_set_id = o.option_set_id and lower(p.name) = lower(sqlc.arg(from_phase)::text) limit 1), '')::text as from_category
from elements e join options o on o.tenant_id = e.tenant_id and o.id = e.state_id where e.id = sqlc.arg(element_id)::uuid;

-- Un esercizio o un periodo chiuso non cambia più: i suoi budget restano com'erano.
-- name: ReleaseBudgets :many
update budgets b set status = 'released' from fiscal_years f
where f.tenant_id = b.tenant_id and f.id = b.fiscal_year_id and f.status <> 'closed' and b.element_id::text = any(sqlc.arg(element_ids)::text[]) and b.status = 'approved'
  and not exists (select 1 from budget_allocations a join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id where a.id = b.allocation_id and p.status = 'closed')
returning b.id, b.fiscal_year_id;

-- L'ultimo budget tornato libero di ogni esercizio, se nel frattempo non ne è stato approvato un altro.
-- name: ReleasedBudgets :many
select distinct on (b.fiscal_year_id, b.kind = 'forecast') b.id, b.fiscal_year_id, b.kind, b.allocation_id,
       (select coalesce(sum(budget_line_effective(l.id, l.amount_cents)), 0) from budget_lines l where l.tenant_id = b.tenant_id and l.budget_id = b.id)::bigint as cents
from budgets b join fiscal_years f on f.tenant_id = b.tenant_id and f.id = b.fiscal_year_id and f.status <> 'closed'
where b.element_id = sqlc.arg(element_id)::uuid and b.status = 'released'
  and not exists (select 1 from budgets x where x.element_id = b.element_id and x.fiscal_year_id = b.fiscal_year_id and x.status = 'approved' and (x.kind = 'forecast') = (b.kind = 'forecast'))
order by b.fiscal_year_id, b.kind = 'forecast', b.version desc;

-- name: RestoreBudget :exec
update budgets set status = 'approved' where id = $1;

-- Chiude i conti del lavoro a cui appartiene l'elemento, se è finito (budget_settle); con un lavoro ancora aperto non fa niente.
-- name: SettleWork :many
select s.id::text as id, s.fiscal_year_id::text as fiscal_year_id, s.returned_cents::bigint as returned_cents from budget_settle(sqlc.arg(element_id)::uuid) s;

-- I budget chiusi di un lavoro che riparte, negli esercizi e nei periodi ancora aperti.
-- name: SettledBudgets :many
select b.id, b.fiscal_year_id, b.kind, b.allocation_id,
       (select coalesce(sum(l.returned_cents), 0) from budget_lines l where l.tenant_id = b.tenant_id and l.budget_id = b.id)::bigint as cents
from budgets b join fiscal_years f on f.tenant_id = b.tenant_id and f.id = b.fiscal_year_id and f.status <> 'closed'
where b.element_id in (select w.id from finance_work(sqlc.arg(element_id)::uuid) w(id)) and b.status = 'approved' and b.settled_at is not null
  and not exists (select 1 from budget_allocations a join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id where a.tenant_id = b.tenant_id and a.id = b.allocation_id and p.status = 'closed')
order by b.fiscal_year_id, b.id;

-- name: ReopenBudget :exec
update budgets set settled_at = null where id = $1;

-- name: TakeBackReturned :exec
update budget_lines set returned_cents = 0 where budget_id = $1 and returned_cents <> 0;

-- Che cosa aspetta una decisione sui soldi di un lavoro: il suo budget e gli spostamenti che ne toccano le voci.
-- name: SubmittedRequests :many
select b.approval_request_id::text as id from budgets b where b.element_id = sqlc.arg(element_id)::uuid and b.status = 'submitted' and b.approval_request_id is not null
union
select t.approval_request_id::text from budget_transfers t join budget_lines l on l.tenant_id = t.tenant_id and l.id in (t.from_line_id, t.to_line_id)
join budgets b on b.tenant_id = l.tenant_id and b.id = l.budget_id
where b.element_id = sqlc.arg(element_id)::uuid and t.status = 'pending' and t.approval_request_id is not null;

-- Le aree che pagano i lavori che si chiudono: quanto era approvato, area per area, nei periodi ancora aperti.
-- name: AreaBudgetsOf :many
select a.id as allocation_id, a.period_id, (select min(w.id::text) from finance_work(b.element_id) w(id))::text as work, min(e.ref)::text as element_key,
       coalesce(sum(budget_line_effective(l.id, l.amount_cents)), 0)::bigint as cents
from budgets b join budget_allocations a on a.tenant_id = b.tenant_id and a.id = b.allocation_id and a.kind <> 'element'
join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id and p.status <> 'closed'
join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id
join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
  and (l.period is null or (l.period >= date_trunc('month', p.start_date)::date and l.period <= p.end_date))
where b.element_id::text = any(sqlc.arg(element_ids)::text[]) and b.status in ('approved', 'released') and b.kind <> 'forecast'
group by 1, 2, 3 order by 2, 1, 3;

-- Chi segue i fondi che hanno pagato questi lavori.
-- name: FundOwnersOf :many
select distinct f.owner_id::text as id from budgets b
cross join lateral budget_payer(b.allocation_id) bp
join budget_funds f on f.id = bp.fund_id and f.owner_id is not null
where b.element_id::text = any(sqlc.arg(element_ids)::text[]) and b.kind <> 'forecast' and b.status in ('approved', 'released');
