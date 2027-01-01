-- I soldi chiesti in più (o in meno) a lavoro già approvato: dal business, quando il progetto torna alla richiesta, o da chi guida il
-- progetto con una variazione. Ogni domanda diventa una nuova versione del budget con la sua catena di firme; se la versione
-- non può partire resta qui con il motivo, perché chi prepara i budget la riprenda.
create table budget_asks (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    id uuid not null default gen_random_uuid(),
    origin text not null check (origin in ('business', 'change')),
    source_id uuid not null,
    element_id uuid not null,
    project_id uuid not null,
    delta_cents bigint not null check (delta_cents <> 0),
    extra_days integer not null default 0 check (extra_days >= 0),
    reason text not null default '' check (length(reason) <= 4000),
    status text not null default 'to_send' check (status in ('to_send', 'submitted', 'approved', 'rejected', 'withdrawn')),
    budget_id uuid,
    base_cents bigint,
    blocked_code text,
    blocked_params jsonb,
    granted_cents bigint,
    decision_note text not null default '',
    asked_by uuid,
    asked_at timestamp with time zone not null default now(),
    decided_by uuid,
    decided_at timestamp with time zone,
    primary key (tenant_id, id),
    check ((status in ('to_send', 'submitted')) = (decided_at is null)),
    check (status <> 'submitted' or budget_id is not null),
    foreign key (tenant_id, element_id) references elements(tenant_id, id) on delete cascade,
    foreign key (tenant_id, project_id) references elements(tenant_id, id) on delete cascade,
    foreign key (tenant_id, budget_id) references budgets(tenant_id, id) on delete set null (budget_id),
    foreign key (tenant_id, asked_by) references members(tenant_id, id) on delete set null (asked_by),
    foreign key (tenant_id, decided_by) references members(tenant_id, id) on delete set null (decided_by)
);
comment on column budget_asks.source_id is 'Il ritorno alla richiesta (business) o la variazione del progetto (change) da cui nasce la domanda';
comment on column budget_asks.element_id is 'Di chi è il budget da rivedere: la richiesta o il progetto';
comment on column budget_asks.base_cents is 'Quanto valeva il budget in vigore, anni dopo compresi, quando è nata la versione nuova: da qui si capisce quanto è stato concesso';
comment on column budget_asks.blocked_code is 'Perché la versione del budget non è partita: il codice dell''errore, con i suoi parametri';
create index budget_asks_element on budget_asks (tenant_id, element_id);
create index budget_asks_project on budget_asks (tenant_id, project_id);
create index budget_asks_budget on budget_asks (tenant_id, budget_id) where budget_id is not null;
create index budget_asks_to_send on budget_asks (tenant_id, asked_at) where status = 'to_send';
create unique index budget_asks_source_open on budget_asks (tenant_id, source_id) where status in ('to_send', 'submitted');
create index budget_asks_asked_by on budget_asks (tenant_id, asked_by) where asked_by is not null;
create index budget_asks_decided_by on budget_asks (tenant_id, decided_by) where decided_by is not null;
select enable_tenant_rls('budget_asks');
grant select, insert, update, delete on budget_asks to mytrack_app;

-- La baseline che nasce da un budget già firmato: stesso piano, soldi nuovi.
alter table plan_baselines add column from_budget boolean not null default false;

-- Chi decide la chiusura di un progetto che ha una richiesta: di partenza il business, anche per chi c'era già.
alter table demand_settings add column business_closes boolean not null default true;

-- Oltre a «non fattibile così», chi guida il progetto può proporre al business di chiuderlo. plan_updated: quando il piano ha
-- tenuto conto dei giorni in più chiesti dal business.
alter table demand_returns
    drop constraint demand_returns_outcome_check,
    add constraint demand_returns_outcome_check check (outcome in ('not_feasible', 'close_proposed')),
    add column plan_updated_at timestamp with time zone,
    add column plan_updated_by uuid,
    add foreign key (tenant_id, plan_updated_by) references members(tenant_id, id) on delete set null (plan_updated_by);
create index demand_returns_plan_updated_by on demand_returns (tenant_id, plan_updated_by) where plan_updated_by is not null;

-- I giorni in più dati dal business che il piano non ha ancora: finché non nasce una baseline nuova o chi guida il progetto non
-- dice di averne tenuto conto. Se con i giorni si aspettano anche dei soldi, prima si decide su quelli.
create view days_to_plan with (security_invoker = true) as
select r.tenant_id, r.id, r.project_id, r.request_id, (r.variation ->> 'extra_days')::int as days, r.decision_note as note, r.decided_by, r.decided_at
from demand_returns r
where r.status = 'variation' and coalesce((r.variation ->> 'extra_days')::int, 0) > 0 and r.plan_updated_at is null
  and not exists (select 1 from plan_baselines b where b.tenant_id = r.tenant_id and b.project_id = r.project_id and b.created_at > r.decided_at and not b.from_budget)
  and not exists (select 1 from budget_asks a where a.tenant_id = r.tenant_id and a.source_id = r.id and a.status in ('to_send', 'submitted'));
grant select on days_to_plan to mytrack_app;
