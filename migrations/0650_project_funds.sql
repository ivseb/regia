-- regia:never-distributed 10a91b5eca38ae24ec3499c353e8f4428a4801a929166d799e26083654777fd9
-- Fondi per i progetti: soldi dell'anno che non sono di nessun reparto. Li ricevono le richieste che vincono il confronto.
-- Un'organizzazione che non ne crea lavora come prima: ogni richiesta la paga un'area.
create table budget_funds (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    id uuid not null default gen_random_uuid(),
    name text not null check (length(btrim(name)) between 1 and 120),
    owner_id uuid,
    body_id uuid,
    propose_over_cents bigint check (propose_over_cents >= 0),
    archived boolean not null default false,
    created_by uuid,
    created_at timestamptz not null default now(),
    primary key (tenant_id, id),
    foreign key (tenant_id, owner_id) references members(tenant_id, id) on delete set null (owner_id),
    foreign key (tenant_id, body_id) references governance_bodies(tenant_id, id) on delete set null (body_id),
    foreign key (tenant_id, created_by) references members(tenant_id, id) on delete set null (created_by)
);
comment on column budget_funds.body_id is 'L''organo che firma i budget pagati dal fondo; vuoto = le regole di approvazione dei budget';
comment on column budget_funds.propose_over_cents is 'Regia propone il fondo per le richieste che costano più di così; vuoto = sempre';
create unique index budget_funds_name on budget_funds (tenant_id, lower(btrim(name))) where not archived;
create index budget_funds_owner on budget_funds (tenant_id, owner_id) where owner_id is not null;
create index budget_funds_body on budget_funds (tenant_id, body_id) where body_id is not null;
create index budget_funds_created_by on budget_funds (tenant_id, created_by) where created_by is not null;
select enable_tenant_rls('budget_funds');
grant select, insert, update, delete on budget_funds to mytrack_app;

-- Il fondo in un periodo è un nodo dell'albero del budget, accanto alle aree.
alter table budget_allocations add column fund_id uuid,
    add foreign key (tenant_id, fund_id) references budget_funds(tenant_id, id),
    drop constraint allocation_shape,
    drop constraint budget_allocations_kind_check;
alter table budget_allocations
    add constraint budget_allocations_kind_check check (kind in ('root', 'unit', 'fund', 'element')),
    add constraint allocation_shape check (
        (kind = 'root') = (parent_id is null) and (kind = 'unit') = (org_unit_id is not null)
        and (kind = 'fund') = (fund_id is not null) and (kind = 'element') = (element_id is not null));
drop index budget_alloc_target_uq;
create unique index budget_alloc_target_uq on budget_allocations (tenant_id, period_id,
    coalesce(org_unit_id, element_id, fund_id), coalesce(nature, ''), coalesce(funding_source_id, '00000000-0000-0000-0000-000000000000'))
    where kind <> 'root';
create index budget_allocations_fund on budget_allocations (tenant_id, fund_id) where fund_id is not null;

create or replace function budget_alloc_frozen() returns trigger language plpgsql as $$
begin
  if new.period_id is distinct from old.period_id or new.parent_id is distinct from old.parent_id
     or new.kind is distinct from old.kind or new.org_unit_id is distinct from old.org_unit_id
     or new.element_id is distinct from old.element_id or new.fund_id is distinct from old.fund_id then
    raise exception 'periodo, padre e destinatario di uno stanziamento non cambiano' using errcode = '23514';
  end if;
  return new;
end $$;

-- Chi segue un fondo ne vede i numeri anche se non segue la finanza.
alter policy alloc_visible on budget_allocations
    using ((select app_finance()) or unit_path && (select coalesce(array_agg(u.u), '{}') from visible_org_units((select app_member())) u(u))
        or element_id in (select managed_elements((select app_member())))
        or fund_id in (select f.id from budget_funds f where f.owner_id = (select app_member())))
    with check ((select app_finance()) or unit_path && (select coalesce(array_agg(u.u), '{}') from visible_org_units((select app_member())) u(u))
        or element_id in (select managed_elements((select app_member()))));

-- Quando, ogni anno, i progetti ricevono i soldi approvati. Senza periodi li hanno tutti subito.
create table budget_release_dates (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    month smallint not null check (month between 1 and 12),
    day smallint not null default 1 check (day between 1 and 28),
    primary key (tenant_id, month, day)
);
select enable_tenant_rls('budget_release_dates');
grant select, insert, update, delete on budget_release_dates to mytrack_app;

-- Una voce di budget può costare anche negli anni dopo: quei soldi si approvano insieme agli altri, ma restano promessi
-- finché la finanza non li conferma preparando il loro anno. year_offset 1 = l'esercizio dopo quello del budget.
create table budget_line_years (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    line_id uuid not null,
    year_offset smallint not null check (year_offset between 1 and 5),
    amount_cents bigint not null check (amount_cents > 0),
    primary key (tenant_id, line_id, year_offset),
    foreign key (tenant_id, line_id) references budget_lines(tenant_id, id) on delete cascade
);
select enable_tenant_rls('budget_line_years');
grant select, insert, update, delete on budget_line_years to mytrack_app;

create table budget_promises (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    id uuid not null default gen_random_uuid(),
    budget_id uuid not null,
    element_id uuid not null,
    starts_on date not null,
    year_offset smallint not null,
    amount_cents bigint not null check (amount_cents > 0),
    fund_id uuid,
    org_unit_id uuid,
    status text not null default 'promised' check (status in ('promised', 'confirmed', 'removed')),
    note text not null default '' check (length(note) <= 500),
    new_budget_id uuid,
    decided_by uuid,
    decided_at timestamptz,
    primary key (tenant_id, id),
    unique (tenant_id, budget_id, year_offset),
    check ((status = 'promised') = (decided_at is null)),
    foreign key (tenant_id, budget_id) references budgets(tenant_id, id) on delete cascade,
    foreign key (tenant_id, element_id) references elements(tenant_id, id) on delete cascade,
    foreign key (tenant_id, fund_id) references budget_funds(tenant_id, id),
    foreign key (tenant_id, org_unit_id) references org_units(tenant_id, id),
    foreign key (tenant_id, new_budget_id) references budgets(tenant_id, id) on delete set null (new_budget_id),
    foreign key (tenant_id, decided_by) references members(tenant_id, id) on delete set null (decided_by)
);
comment on table budget_promises is 'I soldi approvati per gli anni dopo, uno per esercizio: promessi, poi confermati o tolti dalla finanza';
create index budget_promises_element on budget_promises (tenant_id, element_id);
create index budget_promises_year on budget_promises (tenant_id, starts_on) where status = 'promised';
create index budget_promises_fund on budget_promises (tenant_id, fund_id) where fund_id is not null;
create index budget_promises_unit on budget_promises (tenant_id, org_unit_id) where org_unit_id is not null;
create index budget_promises_new_budget on budget_promises (tenant_id, new_budget_id) where new_budget_id is not null;
create index budget_promises_decided_by on budget_promises (tenant_id, decided_by) where decided_by is not null;
select enable_tenant_rls('budget_promises');
grant select, insert, update, delete on budget_promises to mytrack_app;

-- Una promessa vale finché vale il budget da cui nasce: una revisione, un annullamento o la fine del lavoro la spengono.
create view open_budget_promises with (security_invoker = true) as
select p.* from budget_promises p join budgets b on b.tenant_id = p.tenant_id and b.id = p.budget_id
where p.status = 'promised' and b.status = 'approved' and b.settled_at is null;
grant select on open_budget_promises to mytrack_app;

-- Le rate di un progetto in un esercizio: quanto riceve a ogni periodo di sblocco. Quelle già date hanno la loro tranche.
create table project_installments (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    project_id uuid not null,
    fiscal_year_id uuid not null,
    position smallint not null check (position between 1 and 24),
    due_on date not null,
    amount_cents bigint not null check (amount_cents >= 0),
    tranche_id uuid,
    primary key (tenant_id, project_id, fiscal_year_id, position),
    foreign key (tenant_id, project_id) references elements(tenant_id, id) on delete cascade,
    foreign key (tenant_id, fiscal_year_id) references fiscal_years(tenant_id, id) on delete cascade,
    foreign key (tenant_id, tranche_id) references project_budget_tranches(tenant_id, id) on delete set null (tranche_id)
);
create index project_installments_year on project_installments (tenant_id, fiscal_year_id);
create index project_installments_tranche on project_installments (tenant_id, tranche_id) where tranche_id is not null;
select enable_tenant_rls('project_installments');
grant select, insert, update, delete on project_installments to mytrack_app;

-- La gara: per quali soldi competono le richieste della campagna (vuoto = tutto il budget dell'anno) e quanto si propone
-- di dare a ciascuna. Zero = non ora.
alter table demand_campaigns add column fund_id uuid,
    add foreign key (tenant_id, fund_id) references budget_funds(tenant_id, id);
create index demand_campaigns_fund on demand_campaigns (tenant_id, fund_id) where fund_id is not null;
create table demand_campaign_proposals (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    campaign_id uuid not null,
    element_id uuid not null,
    amount_cents bigint not null check (amount_cents >= 0),
    later_cents bigint not null default 0 check (later_cents >= 0),
    asked_cents bigint not null default 0 check (asked_cents >= 0),
    later_asked_cents bigint not null default 0 check (later_asked_cents >= 0),
    note text not null default '' check (length(note) <= 500),
    updated_by uuid,
    updated_at timestamptz not null default now(),
    primary key (tenant_id, campaign_id, element_id),
    foreign key (tenant_id, campaign_id) references demand_campaigns(tenant_id, id) on delete cascade,
    foreign key (tenant_id, element_id) references elements(tenant_id, id) on delete cascade,
    foreign key (tenant_id, updated_by) references members(tenant_id, id) on delete set null (updated_by)
);
create index demand_campaign_proposals_element on demand_campaign_proposals (tenant_id, element_id);
create index demand_campaign_proposals_by on demand_campaign_proposals (tenant_id, updated_by) where updated_by is not null;
select enable_tenant_rls('demand_campaign_proposals');
grant select, insert, update, delete on demand_campaign_proposals to mytrack_app;

-- Quanto di un fondo si può ancora vincere in un esercizio: ciò che c'è, meno ciò che è già andato a chi non è in gara e
-- ciò che è promesso ai lavori degli anni prima. Chi gestisce la gara lo vede anche senza vedere il budget delle aree.
create function fund_open_cents(p_fund uuid, p_year uuid, p_campaign uuid) returns bigint language sql stable
    security definer set search_path to 'public', 'pg_temp' as $$
  with nodes as (
    select a.id from budget_allocations a join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id
    where a.tenant_id = app_tenant() and a.fund_id = p_fund and p.fiscal_year_id = p_year)
  select (coalesce((select sum(m.amount_cents) from budget_movements m where m.allocation_id in (select id from nodes)), 0)
    - coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budgets b
        join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
        where b.allocation_id in (select id from nodes) and b.status = 'approved' and b.kind <> 'forecast'
          and not exists (select 1 from ext_demand d where d.tenant_id = b.tenant_id and d.element_id = b.element_id and d.campaign_id = p_campaign)), 0)
    - coalesce((select sum(p.amount_cents) from open_budget_promises p join fiscal_years f on f.tenant_id = p.tenant_id and f.id = p_year
        where p.tenant_id = app_tenant() and p.fund_id = p_fund and p.starts_on between f.start_date and f.end_date), 0))::bigint
$$;

-- Quanto di uno stanziamento è già dato con budget approvati.
create function allocation_given_cents(p_allocation uuid) returns bigint language sql stable as $$
  select coalesce(sum(budget_line_effective(l.id, l.amount_cents)), 0)::bigint from budgets b
  join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
  where b.allocation_id = p_allocation and b.status = 'approved' and b.kind <> 'forecast'
$$;

-- Chi paga un budget: il fondo o l'area. Deve saperlo anche chi scrive, approva o mette in gara il budget senza vedere i soldi
-- delle aree.
create function budget_payer(p_allocation uuid, out fund_id uuid, out org_unit_id uuid, out name text) language sql stable
    security definer set search_path to 'public', 'pg_temp' as $$
  select a.fund_id, a.org_unit_id, coalesce(u.name, a.name, '') from budget_allocations a
  left join org_units u on u.tenant_id = a.tenant_id and u.id = a.org_unit_id where a.tenant_id = app_tenant() and a.id = p_allocation
$$;

-- La fotografia del portafoglio ricorda anche quanto era stato chiesto, quanto è promesso per dopo e che cosa resta fuori.
alter table portfolio_baseline_items add column asked_cents bigint, add column later_cents bigint not null default 0, add column note text not null default '',
    drop constraint portfolio_baseline_items_amount_source_check,
    add constraint portfolio_baseline_items_amount_source_check check (amount_source in ('approved_budget', 'written_budget', 'estimate_high', 'none'));
