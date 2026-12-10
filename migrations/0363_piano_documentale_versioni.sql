-- Versioni del piano documentale (K5): a ogni salvataggio si conserva il piano com'era, così si vede cosa conteneva
-- ogni versione e si può tornare a una precedente. Come per «Chi approva» (approval_policy_versions): una riga per
-- versione; l'ultima è quella in vigore. Il primo salvataggio conserva anche il piano di partenza (versione 1, senza autore).
create table document_plan_versions (
  tenant_id uuid not null references tenants(id) on delete cascade,
  version integer not null check (version > 0),
  rows jsonb not null,
  settings jsonb not null,
  created_by uuid,
  created_at timestamptz,
  -- La versione da cui si è partiti con «Torna a questa versione» (nulla per i salvataggi normali).
  restored_from integer,
  primary key (tenant_id, version),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by)
);
create index on document_plan_versions (tenant_id, created_by) where created_by is not null;
select enable_tenant_rls('document_plan_versions');
