-- I nomi della criticita' delle applicazioni scelti dall'azienda (api/criticita.go, docs/applicazioni.md): i quattro valori
-- di sistema (low, medium, high, critical) restano quelli che usano gli SLA e le regole delle vulnerabilita'; qui si
-- cambia solo come si chiamano a schermo (es. «Tier 1», «Tier 2»...). Senza riga vale il nome di sistema.
create table criticality_labels (
  tenant_id uuid not null references tenants(id) on delete cascade,
  system_value text not null check (system_value in ('low','medium','high','critical')),
  label text not null check (length(label) between 1 and 60),
  ordinal integer not null default 0,
  primary key (tenant_id, system_value)
);
select enable_tenant_rls('criticality_labels');
