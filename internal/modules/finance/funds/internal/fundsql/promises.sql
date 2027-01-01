-- name: Promises :many
-- I soldi promessi per l'esercizio di un periodo, con quelli già confermati o tolti.
select p.id, p.element_id, coalesce(e.ref, '')::text as ref,
  (case when e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) then e.title else sqlc.arg(hidden_label)::text end)::text as title,
  p.amount_cents, p.status, p.note, coalesce(f.name, u.name, '')::text as payer, p.fund_id, p.starts_on
from budget_promises p join budgets b on b.tenant_id = p.tenant_id and b.id = p.budget_id
join elements e on e.tenant_id = p.tenant_id and e.id = p.element_id and e.deleted_at is null
join budget_periods q on q.id = sqlc.arg(period_id) join fiscal_years y on y.tenant_id = q.tenant_id and y.id = q.fiscal_year_id
left join budget_funds f on f.tenant_id = p.tenant_id and f.id = p.fund_id
left join org_units u on u.tenant_id = p.tenant_id and u.id = p.org_unit_id
where p.starts_on between y.start_date and y.end_date and ((b.status = 'approved' and b.settled_at is null) or p.status = 'confirmed')
order by e.title, p.id;

-- name: PromiseForDecision :one
select p.id, p.budget_id, p.element_id, p.starts_on, p.year_offset, p.amount_cents, p.fund_id, p.org_unit_id, p.status,
  (b.status = 'approved' and b.settled_at is null)::boolean as valid, coalesce(f.name, u.name, '')::text as payer, b.created_by, e.title
from budget_promises p join budgets b on b.tenant_id = p.tenant_id and b.id = p.budget_id
join elements e on e.tenant_id = p.tenant_id and e.id = p.element_id
left join budget_funds f on f.tenant_id = p.tenant_id and f.id = p.fund_id
left join org_units u on u.tenant_id = p.tenant_id and u.id = p.org_unit_id
where p.id::text = sqlc.arg(id)::text for update of p;

-- name: YearOf :one
select id, name, status from fiscal_years where sqlc.arg(day)::date between start_date and end_date;

-- name: PayerNode :one
-- Da dove si prendono, in quell'esercizio, i soldi del fondo o dell'area che li ha promessi.
select a.id::text as id from budget_allocations a join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id
where p.fiscal_year_id = sqlc.arg(fiscal_year_id) and p.status <> 'closed' and not a.archived
  and ((a.kind = 'fund' and a.fund_id = sqlc.narg(fund_id)::uuid) or (a.kind = 'unit' and a.org_unit_id = sqlc.narg(org_unit_id)::uuid))
order by p.start_date, a.nature nulls first limit 1;

-- name: PromisedLines :many
select l.cost_category_id, l.org_unit_id, l.funding_source_id, l.note, y.amount_cents
from budget_lines l join budget_line_years y on y.tenant_id = l.tenant_id and y.line_id = l.id
where l.budget_id = sqlc.arg(budget_id) and y.year_offset = sqlc.arg(year_offset) order by l.id;

-- name: ApprovedInYear :one
select id::text as id from budgets where element_id = $1 and fiscal_year_id = $2 and status = 'approved' and kind <> 'forecast' for update;

-- name: ConfirmPromise :exec
update budget_promises set status = 'confirmed', decided_by = sqlc.narg(decided_by), decided_at = now() where id = sqlc.arg(id);

-- name: LinkConfirmed :exec
update budget_promises set new_budget_id = sqlc.arg(new_budget_id)::uuid where id = sqlc.arg(id);

-- name: RemovePromise :exec
update budget_promises set status = 'removed', note = sqlc.arg(note), decided_by = sqlc.narg(decided_by), decided_at = now() where id = sqlc.arg(id);

-- name: RestorePromise :exec
update budget_promises set status = 'promised', note = '', decided_by = null, decided_at = null where id = $1;

-- name: WhoFollows :many
-- Chi segue il lavoro: gli assegnatari della richiesta e dei progetti nati da lei.
select distinct e.assignee_id::text as member_id from elements e
where e.id in (select w.id from finance_work(sqlc.arg(element_id)) w(id)) and e.assignee_id is not null and e.deleted_at is null;
