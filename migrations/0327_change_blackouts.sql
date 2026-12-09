-- Ondata 3: blocchi dei rilasci condivisi dell'organizzazione. Finora i blocchi stavano dentro la regola
-- «finestra di rilascio» di ogni ambiente; questo elenco vale per tutti gli ambienti indicati (o per tutti,
-- se l'elenco degli ambienti è vuoto) e lo legge la regola insieme ai blocchi propri. Si gestisce dal
-- calendario dei change.
create table change_blackouts (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  date_from date not null,
  date_to date not null,
  label text not null default '' check (length(label) <= 120),
  environments text[] not null default '{}',
  created_by uuid,
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by),
  constraint change_blackouts_range check (date_to >= date_from)
);
create index change_blackouts_range_idx on change_blackouts (tenant_id, date_from, date_to);
create index change_blackouts_created_by_idx on change_blackouts (tenant_id, created_by) where created_by is not null;
select enable_tenant_rls('change_blackouts');
