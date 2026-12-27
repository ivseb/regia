-- Un lavoro finito non tiene i soldi che non ha usato: tornano liberi all'area che glieli aveva dati, come per un lavoro
-- annullato. Il suo budget però resta approvato, perché le spese sono state fatte: su ogni voce si segna quanto è tornato, e
-- l'importo che conta nelle somme (budget_line_effective) scende di altrettanto. Se dopo la fine arriva ancora una fattura
-- il conto si rifà da solo, quindi torna di meno.
alter table budgets add column settled_at timestamptz;
alter table budget_lines add column returned_cents bigint not null default 0 constraint budget_lines_returned_not_negative check (returned_cents >= 0);
create index budgets_settled_idx on budgets (tenant_id, element_id) where settled_at is not null;

create or replace function budget_line_effective(line uuid, amount bigint) returns bigint
    language sql stable
    as $$
  select amount
    + coalesce((select sum(t.amount_cents) from budget_transfers t where t.to_line_id = line and t.status = 'approved'), 0)::bigint
    - coalesce((select sum(t.amount_cents) from budget_transfers t where t.from_line_id = line and t.status = 'approved'), 0)::bigint
    - coalesce((select l.returned_cents from budget_lines l where l.id = line), 0)
$$;

-- Quanto torna da ogni voce dei budget chiusi di un lavoro. Il conto si fa per periodo dell'area che paga (per esercizio se
-- il budget non ha un'area): budget meno speso e ordinato. Torna prima dalle categorie che hanno speso meno, in proporzione;
-- l'arrotondamento cumulato non perde né crea centesimi. Esercizi e periodi chiusi non si toccano.
create function budget_return_unused(p uuid) returns void
    language sql
    as $$
  with work as (select w.id from finance_work(p) w(id)),
  ln as (
    select l.id, l.cost_category_id as cat, b.fiscal_year_id as fy,
           case when pr.id is null or (pr.start_date = f.start_date and pr.end_date = f.end_date)
                  or not (l.period is null or (l.period >= date_trunc('month', pr.start_date)::date and l.period <= pr.end_date))
                then f.id else pr.id end as grp,
           budget_line_effective(l.id, l.amount_cents) + l.returned_cents as gross
    from work w join budgets b on b.element_id = w.id and b.settled_at is not null and b.status = 'approved' and b.kind <> 'forecast'
    join fiscal_years f on f.tenant_id = b.tenant_id and f.id = b.fiscal_year_id and f.status <> 'closed'
    join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
    left join budget_allocations a on a.tenant_id = b.tenant_id and a.id = b.allocation_id
    left join budget_periods pr on pr.tenant_id = a.tenant_id and pr.id = a.period_id
    where pr.status is distinct from 'closed'
  ),
  grps as (
    select g.grp, coalesce(pr.start_date, f.start_date) as from_date, coalesce(pr.end_date, f.end_date) as to_date, pr.id is not null as is_period
    from (select distinct grp from ln) g left join budget_periods pr on pr.id = g.grp left join fiscal_years f on f.id = g.grp
  ),
  used as (
    select x.grp, x.cat, sum(x.cents) as cents from (
      select (select g.grp from grps g where r.period >= date_trunc('month', g.from_date)::date and r.period <= g.to_date order by g.is_period desc limit 1) as grp,
             r.cost_category_id as cat, r.amount_base_cents as cents
      from cost_rollups r where r.element_id in (select f.id from work w cross join lateral finance_family(w.id) f(id))
    ) x where x.grp is not null group by 1, 2
  ),
  cats as (
    select b.grp, b.cat, b.gross, greatest(b.gross - coalesce(u.cents, 0), 0) as under
    from (select grp, cat, sum(gross) as gross from ln group by 1, 2) b left join used u on u.grp = b.grp and u.cat = b.cat
  ),
  tot as (
    select c.grp, sum(c.under) as under, greatest(sum(c.gross) - coalesce((select sum(u.cents) from used u where u.grp = c.grp), 0), 0) as back
    from cats c group by c.grp
  ),
  cum as (
    select l.id, t.back, t.under, c.under * l.gross / nullif(c.gross, 0) as w,
           sum(c.under * l.gross / nullif(c.gross, 0)) over (partition by l.grp order by l.cat, l.id) as upto
    from ln l join cats c on c.grp = l.grp and c.cat = l.cat join tot t on t.grp = l.grp
  ),
  back as (
    select id, coalesce(round(back * upto / nullif(under, 0)) - round(back * (upto - w) / nullif(under, 0)), 0)::bigint as cents from cum
  )
  update budget_lines l set returned_cents = greatest(b.cents, 0) from back b where l.id = b.id and l.returned_cents <> greatest(b.cents, 0)
$$;

-- Chiude i conti di un lavoro se è finito: tutte le sue richieste e i suoi progetti sono in una fase conclusa o annullata,
-- e almeno uno è concluso. Restituisce i budget chiusi adesso, con quanto torna da ognuno.
create function budget_settle(p uuid) returns table(id uuid, fiscal_year_id uuid, returned_cents bigint)
    language plpgsql
    as $$
declare
  closed uuid[];
begin
  if (select coalesce(bool_and(o.category in ('done', 'cancelled')) and bool_or(o.category = 'done'), false)
      from finance_work(p) w(id) join elements e on e.id = w.id left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id) is not true then
    return;
  end if;
  with c as (
    update budgets b set settled_at = now() from fiscal_years f
    where f.tenant_id = b.tenant_id and f.id = b.fiscal_year_id and f.status <> 'closed'
      and b.element_id in (select w.id from finance_work(p) w(id)) and b.status = 'approved' and b.kind <> 'forecast' and b.settled_at is null
      and not exists (select 1 from budget_allocations a join budget_periods q on q.tenant_id = a.tenant_id and q.id = a.period_id
        where a.tenant_id = b.tenant_id and a.id = b.allocation_id and q.status = 'closed')
    returning b.id
  ) select array_agg(c.id) into closed from c;
  perform budget_return_unused(p);
  return query select b.id, b.fiscal_year_id, (select coalesce(sum(l.returned_cents), 0)::bigint from budget_lines l where l.budget_id = b.id)
    from budgets b where b.id = any(closed);
end $$;

-- Una spesa su un lavoro già finito rifà il conto di quanto torna.
create function budget_costs_changed(p_tenant uuid, p_elements uuid[]) returns void
    language plpgsql
    as $$
declare
  root uuid;
begin
  if not exists (select 1 from budgets b where b.tenant_id = p_tenant and b.settled_at is not null) then
    return;
  end if;
  for root in
    with recursive up as (
      select e.id as seed, e.id, e.parent_id, 0 as depth from elements e where e.tenant_id = p_tenant and e.id = any(p_elements)
      union
      select u.seed, e.id, e.parent_id, u.depth + 1 from up u left join ext_impact x on x.element_id = u.id
      join elements e on e.id = coalesce(x.request_id, u.parent_id) where u.depth < 30
    )
    select distinct (select min(w.id::text)::uuid from finance_work(u.id) w(id)) from up u
    where exists (select 1 from ext_demand d where d.element_id = u.id) or exists (select 1 from ext_project q where q.element_id = u.id)
  loop
    if exists (select 1 from finance_work(root) w(id) join budgets b on b.element_id = w.id and b.settled_at is not null) then
      perform budget_return_unused(root);
    end if;
  end loop;
end $$;

create function cost_entries_settled_work() returns trigger
    language plpgsql
    as $$
declare
  r record;
begin
  for r in select c.tenant_id, array_agg(distinct c.element_id) as els from changed c group by c.tenant_id loop
    perform budget_costs_changed(r.tenant_id, r.els);
  end loop;
  return null;
end $$;

-- Dopo cost_rollups_*, che aggiorna i totali: i trigger dello stesso evento partono in ordine di nome.
create trigger settled_work_ins after insert on cost_entries referencing new table as changed for each statement execute function cost_entries_settled_work();
create trigger settled_work_del after delete on cost_entries referencing old table as changed for each statement execute function cost_entries_settled_work();
create trigger settled_work_upd_from after update on cost_entries referencing old table as changed for each statement execute function cost_entries_settled_work();
create trigger settled_work_upd_to after update on cost_entries referencing new table as changed for each statement execute function cost_entries_settled_work();

-- I lavori già finiti.
do $$
declare
  w uuid;
begin
  for w in select distinct (select min(x.id::text)::uuid from finance_work(b.element_id) x(id)) from budgets b
    join elements e on e.id = b.element_id join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
    where b.status = 'approved' and b.kind <> 'forecast' and o.category in ('done', 'cancelled')
  loop
    perform budget_settle(w);
  end loop;
end $$;
