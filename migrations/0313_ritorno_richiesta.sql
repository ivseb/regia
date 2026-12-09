-- Ritorno alla richiesta («non fattibile così») e restituzione del budget non impegnato.
--
-- demand_settings: impostazioni del demand per tenant. return_phase è la fase del processo della
-- richiesta in cui la richiesta torna al business quando il progetto dice «non fattibile così»;
-- vuota = si usa la fase «Da ridecidere» se il processo la ha (organizzazioni nuove), altrimenti
-- l'azione dice che non è configurata.
create table demand_settings (
  tenant_id uuid not null references tenants(id) on delete cascade,
  return_phase text check (return_phase is null or length(return_phase) between 1 and 200),
  updated_by uuid,
  updated_at timestamptz not null default now(),
  primary key (tenant_id),
  foreign key (tenant_id, updated_by) references members (tenant_id, id) on delete set null (updated_by)
);
create index on demand_settings (tenant_id, updated_by);
select enable_tenant_rls('demand_settings');

-- Un ritorno alla richiesta: l'esito del progetto, la motivazione, i vincoli e le alternative, e la
-- decisione del business. Uno solo aperto per richiesta.
create table demand_returns (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  project_id uuid not null,
  request_id uuid not null,
  review_id uuid,                                   -- la valutazione da cui nasce (facoltativa)
  outcome text not null default 'not_feasible' check (outcome in ('not_feasible')),
  reason text not null check (length(btrim(reason)) between 1 and 4000),
  constraints_text text not null default '' check (length(constraints_text) <= 4000),
  -- [{"text": "...", "cost_cents": 123 | null, "days": 5 | null}]
  alternatives jsonb not null default '[]',
  from_phase text not null,                         -- la fase della richiesta prima del ritorno
  to_phase text not null,                           -- la fase di ritorno in cui è stata messa
  status text not null default 'open' check (status in ('open','proceed','variation','closed')),
  created_by uuid,
  created_at timestamptz not null default now(),
  decided_by uuid,
  decided_at timestamptz,
  decision_note text not null default '' check (length(decision_note) <= 4000),
  chosen_alternative integer,                       -- posizione (0...) dell'alternativa scelta
  -- variazione chiesta: {"extra_budget_cents": n, "extra_days": n, "note": "...", "estimate_before_cents": n}
  variation jsonb,
  primary key (tenant_id, id),
  foreign key (tenant_id, project_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, request_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, review_id) references elements (tenant_id, id) on delete set null (review_id),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by),
  foreign key (tenant_id, decided_by) references members (tenant_id, id) on delete set null (decided_by)
);
create index on demand_returns (tenant_id, project_id, created_at);
create index on demand_returns (tenant_id, request_id, created_at);
create index on demand_returns (tenant_id, review_id);
create index on demand_returns (tenant_id, created_by);
create index on demand_returns (tenant_id, decided_by);
create unique index demand_returns_open_uq on demand_returns (tenant_id, request_id) where status = 'open';
select enable_tenant_rls('demand_returns');

-- Restituzione del budget non impegnato alla chiusura di un progetto: dato finanziario, quindi
-- visibile e scrivibile solo con il permesso della finanza (come i movimenti dell'albero).
create table project_budget_returns (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  project_id uuid not null,
  return_id uuid,                                   -- il ritorno alla richiesta da cui nasce, se c'è
  batch_id uuid not null,                           -- il batch dei movimenti «return» in budget_movements
  reason text not null default '',
  total_cents bigint not null check (total_cents >= 0),
  lines jsonb not null default '[]',
  created_by uuid,
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, project_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, return_id) references demand_returns (tenant_id, id) on delete set null (return_id),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by)
);
create index on project_budget_returns (tenant_id, project_id, created_at);
create index on project_budget_returns (tenant_id, return_id);
create index on project_budget_returns (tenant_id, created_by);
select enable_tenant_rls('project_budget_returns');
create policy finance_only on project_budget_returns as restrictive
  using ((select app_finance())) with check ((select app_finance()));
