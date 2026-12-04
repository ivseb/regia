-- Le pipeline (workflow GitHub Actions) di un servizio: nome, file, stato, gli eventi che le
-- avviano e i nomi dei job letti dal file YAML. Il connettore le rilegge quando cambia l'elenco;
-- se il collegamento non ha il permesso «Actions» in lettura lo dice (service_workflow_reads) e
-- la scheda dell'applicazione mostra «elenco dei workflow non leggibile con questo collegamento».

create table service_workflows (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  service_id uuid not null,
  external_id text not null,
  name text not null,
  path text not null default '',
  state text not null default 'active',
  url text not null default '',
  triggers text[] not null default '{}',
  jobs text[] not null default '{}',
  updated_at timestamptz,
  primary key (tenant_id, id),
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade
);
create unique index service_workflows_uq on service_workflows (tenant_id, service_id, external_id);
select enable_tenant_rls('service_workflows');

create table service_workflow_reads (
  tenant_id uuid not null references tenants(id) on delete cascade,
  service_id uuid not null,
  -- ok: elenco letto; unreadable: il collegamento non lo può leggere (permesso mancante o repository non visibile)
  status text not null check (status in ('ok', 'unreadable')),
  reason text not null default '',
  read_at timestamptz not null default now(),
  primary key (tenant_id, service_id),
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade
);
select enable_tenant_rls('service_workflow_reads');
