-- Registro dei commit di un servizio: tutti quelli letti dal branch predefinito, anche senza la
-- chiave di un elemento (element_commits tiene solo quelli che ne citano una). Serve a dire,
-- nella pagina di un rilascio, cosa contiene davvero: i commit fra il rilascio precedente e
-- questo. Il messaggio si conserva solo come titolo (prima riga).

create table service_commits (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  service_id uuid not null,
  sha text not null,
  title text not null default '',
  author text not null default '',
  committed_at timestamptz not null,
  url text not null default '',
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade
);
create unique index service_commits_uq on service_commits (tenant_id, service_id, sha);
create index service_commits_at_idx on service_commits (tenant_id, service_id, committed_at desc);
select enable_tenant_rls('service_commits');
