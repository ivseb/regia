-- Il budget di una richiesta o di un progetto annullato torna libero: prima l'area che lo pagava, l'esercizio e la graduatoria
-- continuavano a contarlo come preso, per un lavoro che non si fa più. «released» è un budget che era approvato: i suoi
-- importi restano leggibili, ma non entra in nessuna somma. Se il lavoro riparte e i soldi ci sono ancora torna approvato.
alter table budgets drop constraint budgets_status_check,
    add constraint budgets_status_check check (status in ('draft', 'submitted', 'approved', 'superseded', 'released'));

update budgets b set status = 'released'
  from elements e join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
  where e.tenant_id = b.tenant_id and e.id = b.element_id and o.category = 'cancelled' and b.status = 'approved'
    and not exists (select 1 from fiscal_years f where f.tenant_id = b.tenant_id and f.id = b.fiscal_year_id and f.status = 'closed')
    and not exists (select 1 from budget_allocations a join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id
      where a.tenant_id = b.tenant_id and a.id = b.allocation_id and p.status = 'closed');
