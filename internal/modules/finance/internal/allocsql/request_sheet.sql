-- L'esercizio di cui una richiesta sta chiedendo i soldi: quello del suo ultimo budget, altrimenti quello del suo periodo di
-- competenza, altrimenti quello di oggi, altrimenti il primo che deve cominciare; vuoto se non ce n'è uno aperto.
-- name: RequestBudgetYear :one
select coalesce(
  (select f.id::text from budgets b join fiscal_years f on f.tenant_id = b.tenant_id and f.id = b.fiscal_year_id
    where b.element_id = sqlc.arg(element_id)::uuid and b.kind <> 'forecast' and b.status in ('draft', 'submitted', 'approved', 'released')
    order by f.start_date desc limit 1),
  (select f.id::text from ext_demand d join budget_periods p on p.tenant_id = d.tenant_id and p.id = d.budget_period_id
    join fiscal_years f on f.tenant_id = p.tenant_id and f.id = p.fiscal_year_id
    where d.element_id = sqlc.arg(element_id)::uuid and f.status <> 'closed'),
  (select f.id::text from fiscal_years f where f.status <> 'closed' and current_date between f.start_date and f.end_date limit 1),
  (select f.id::text from fiscal_years f where f.status <> 'closed' order by (f.start_date < current_date), f.start_date limit 1), '')::text as fiscal_year_id;

-- Quanto è già stato chiesto per un'area e aspetta una decisione.
-- name: PendingAllocationInflow :one
select coalesce(sum(amount_cents), 0)::bigint from allocation_transfers where to_allocation_id = sqlc.arg(allocation_id)::uuid and status = 'pending';

-- name: MemberName :one
select display_name from members where id = sqlc.arg(id)::uuid;

-- Le stime delle richieste di un lavoro, per valuta: owner_ids ed element_ids vanno in coppia, come nei totali.
-- name: WorkEstimates :many
select s.owner_id::text as owner_id, d.currency, sum(coalesce(d.estimate_low_cents, d.estimate_high_cents))::bigint as low_cents,
       sum(coalesce(d.estimate_high_cents, d.estimate_low_cents))::bigint as high_cents
from (select distinct p.owner_id, p.element_id from unnest(sqlc.arg(owner_ids)::uuid[], sqlc.arg(element_ids)::uuid[]) as p(owner_id, element_id)) s
join ext_demand d on d.element_id = s.element_id
where d.estimate_low_cents is not null or d.estimate_high_cents is not null
group by s.owner_id, d.currency order by s.owner_id, d.currency;

-- name: WorkElements :many
select w.id::text from finance_work(sqlc.arg(element_id)::uuid) w(id);

-- I nomi degli esercizi dopo quello indicato: quelli che ci sono, o l'anno in cui cominceranno.
-- name: LaterYearNames :many
select coalesce(n.name, to_char(f.start_date + make_interval(years => o.n), 'YYYY'))::text as name
from fiscal_years f cross join generate_series(1, 5) as o(n)
left join fiscal_years n on n.tenant_id = f.tenant_id and (f.start_date + make_interval(years => o.n))::date between n.start_date and n.end_date
where f.id::text = sqlc.arg(fiscal_year_id)::text order by o.n;
