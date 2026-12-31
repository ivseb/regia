-- I periodi di sblocco hanno un inizio e una fine e sono di un esercizio: cambiano da un anno all'altro. Prima erano solo un
-- giorno, uguale ogni anno, e non si sapeva entro quando una rata andava sbloccata.
create table budget_release_periods (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    fiscal_year_id uuid not null,
    starts_on date not null,
    ends_on date not null check (ends_on >= starts_on),
    primary key (tenant_id, fiscal_year_id, starts_on),
    foreign key (tenant_id, fiscal_year_id) references fiscal_years(tenant_id, id) on delete cascade
);
select enable_tenant_rls('budget_release_periods');
grant select, insert, update, delete on budget_release_periods to mytrack_app;

alter table project_installments add column ends_on date;

do $$
declare t uuid;
begin
  for t in select id from tenants loop
    perform set_config('app.tenant_id', t::text, true);
    -- I giorni già scelti valgono fino alla fine del loro mese, in ogni esercizio ancora aperto.
    insert into budget_release_periods (tenant_id, fiscal_year_id, starts_on, ends_on)
    select t, y.id, d.day, least(y.end_date, (date_trunc('month', d.day) + interval '1 month - 1 day')::date)
      from fiscal_years y cross join budget_release_dates r
      cross join lateral (select make_date(s.yy, r.month, r.day) as day
        from generate_series(date_part('year', y.start_date)::int, date_part('year', y.end_date)::int) as s(yy)) d
     where y.tenant_id = t and r.tenant_id = t and y.status <> 'closed' and d.day between y.start_date and y.end_date;
    update project_installments set ends_on = (date_trunc('month', due_on) + interval '1 month - 1 day')::date where tenant_id = t;
  end loop;
end $$;

alter table project_installments alter column ends_on set not null, add check (ends_on >= due_on);
drop table budget_release_dates;

-- I periodi dell'ultimo esercizio prima di questo che ne ha, spostati nel suo anno: si propongono e si copiano quando nasce.
create function suggested_release_periods(year_id uuid) returns table (starts_on date, ends_on date)
language sql stable set search_path to 'public', 'pg_temp' as $$
  select (p.starts_on + gap.years)::date, least((p.ends_on + gap.years)::date, y.end_date)
  from fiscal_years y
  cross join lateral (select b.id, b.start_date from fiscal_years b where b.tenant_id = y.tenant_id and b.start_date < y.start_date
    and exists (select 1 from budget_release_periods x where x.tenant_id = b.tenant_id and x.fiscal_year_id = b.id)
    order by b.start_date desc limit 1) before
  cross join lateral (select make_interval(years => (date_part('year', y.start_date) - date_part('year', before.start_date))::int) as years) gap
  join budget_release_periods p on p.tenant_id = y.tenant_id and p.fiscal_year_id = before.id
  where y.tenant_id = app_tenant() and y.id = year_id and (p.starts_on + gap.years)::date between y.start_date and y.end_date
  order by 1
$$;

-- Quanto un progetto può usare: le rate e gli importi sbloccati, più i soldi degli anni senza periodi, disponibili da subito.
-- Dove i soldi si sbloccano a mano (project_settings.budget_tranches) contano solo gli importi sbloccati.
create function project_unlocked_cents(project uuid) returns bigint
language sql stable set search_path to 'public', 'pg_temp' as $$
  with given as (
    select t.amount_cents, i.fiscal_year_id from project_budget_tranches t
    left join project_installments i on i.tenant_id = t.tenant_id and i.tranche_id = t.id
    where t.tenant_id = app_tenant() and t.project_id = project
  ), free_years as (
    select b.fiscal_year_id as id, sum(budget_line_effective(l.id, l.amount_cents)) as cents
    from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
    where b.tenant_id = app_tenant() and b.status = 'approved' and b.kind <> 'forecast'
      and (b.element_id = project or b.element_id in (select r.request_id from project_requests r where r.tenant_id = app_tenant() and r.project_id = project and r.carries_request_scope))
      and exists (select 1 from budget_release_periods)
      and not coalesce((select s.budget_tranches from project_settings s), false)
      and not exists (select 1 from budget_release_periods p where p.tenant_id = b.tenant_id and p.fiscal_year_id = b.fiscal_year_id)
    group by b.fiscal_year_id
  )
  select (coalesce((select sum(g.amount_cents) from given g where g.fiscal_year_id is not null and g.fiscal_year_id not in (select f.id from free_years f)), 0)
    + greatest(coalesce((select sum(g.amount_cents) from given g where g.fiscal_year_id is null), 0), coalesce((select sum(f.cents) from free_years f), 0)))::bigint
$$;
