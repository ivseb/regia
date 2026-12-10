-- Verifica di usabilità, C11, C12 e C13: domande e risposte tra chi segue la richiesta e il richiedente.
-- kind = 'ask': chi la segue chiede un chiarimento (in qualsiasi fase) e il richiedente risponde dal portale;
-- kind = 'return': la richiesta è stata rimandata in bozza con una domanda e il richiedente risponde quando la
-- reinvia; la domanda e la risposta restano sulla richiesta anche dopo il reinvio.
create table clarifications (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  element_id uuid not null,
  kind text not null default 'ask' check (kind in ('ask', 'return')),
  question text not null check (length(question) between 1 and 2000),
  asked_by uuid,
  asked_at timestamptz not null default now(),
  answer text check (answer is null or length(answer) between 1 and 2000),
  answered_by uuid,
  answered_at timestamptz,
  primary key (tenant_id, id),
  foreign key (tenant_id, element_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, asked_by) references members (tenant_id, id) on delete set null (asked_by),
  foreign key (tenant_id, answered_by) references members (tenant_id, id) on delete set null (answered_by),
  check ((answer is null) = (answered_at is null))
);
create index clarifications_element_idx on clarifications (tenant_id, element_id, asked_at);
create index clarifications_open_idx on clarifications (tenant_id, element_id) where kind = 'ask' and answered_at is null;
create index clarifications_asked_by_idx on clarifications (tenant_id, asked_by) where asked_by is not null;
create index clarifications_answered_by_idx on clarifications (tenant_id, answered_by) where answered_by is not null;
-- La risposta al rimando si registra una sola volta per ogni rimando (stesso istante di quando è stata rimandata).
create unique index clarifications_return_uq on clarifications (tenant_id, element_id, asked_at) where kind = 'return';
select enable_tenant_rls('clarifications');
