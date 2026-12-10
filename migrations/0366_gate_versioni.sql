-- Versioni delle regole del gate per ambiente («Torna a questa»), come per «Chi approva».
-- Ogni salvataggio (o rimozione) copia il «prima» in gate_policy_versions e aumenta la versione
-- in vigore. La storia è per ambiente, non per riga: se le regole si tolgono e si ricreano, la
-- numerazione continua.

alter table gate_policies add column version integer not null default 1 check (version > 0);

create table gate_policy_versions (
  tenant_id uuid not null references tenants(id) on delete cascade,
  environment text not null,
  version integer not null check (version > 0),
  mode text not null check (mode in ('off','warn','block')),
  rules jsonb not null,
  override_enabled boolean not null,
  override_hours integer not null,
  created_by uuid,
  created_at timestamptz,
  replaced_by uuid,
  replaced_at timestamptz not null default now(),
  -- true se la versione è finita perché le regole dell'ambiente sono state tolte.
  removed boolean not null default false,
  primary key (tenant_id, environment, version),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by),
  foreign key (tenant_id, replaced_by) references members (tenant_id, id) on delete set null (replaced_by)
);
create index on gate_policy_versions (tenant_id, created_by) where created_by is not null;
create index on gate_policy_versions (tenant_id, replaced_by) where replaced_by is not null;
select enable_tenant_rls('gate_policy_versions');
