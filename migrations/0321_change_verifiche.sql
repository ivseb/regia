-- Ondata 3, change come elemento con processo: le verifiche dopo il rilascio. Le voci nascono quando il
-- change entra in «In osservazione» (da un elenco di partenza per organizzazione) e si chiudono con un
-- esito: da fare, ok, ko, non applicabile. Il passaggio «Consegna all'esercizio» le chiede tutte chiuse
-- e senza esiti negativi.
create table change_verifications (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  change_id uuid not null,
  ordinal integer not null,
  item text not null check (length(item) between 1 and 300),
  outcome text not null default 'da_fare' check (outcome in ('da_fare', 'ok', 'ko', 'non_applicabile')),
  note text not null default '' check (length(note) <= 2000),
  decided_by uuid,
  decided_at timestamptz,
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, change_id) references changes (tenant_id, id) on delete cascade,
  foreign key (tenant_id, decided_by) references members (tenant_id, id) on delete set null (decided_by),
  constraint change_verifications_decided check ((outcome = 'da_fare') = (decided_at is null))
);
create unique index change_verifications_ord_uq on change_verifications (tenant_id, change_id, ordinal);
create index on change_verifications (tenant_id, decided_by);
select enable_tenant_rls('change_verifications');
