-- «Chi approva»: politiche di approvazione modificabili da chi amministra l'area
-- (configurazione delegata, seconda ondata; docs/sviluppo/chi-approva.md).
--
-- Ogni salvataggio di una politica ne aumenta la versione e copia il «prima» in
-- approval_policy_versions (servirà anche al ripristino). Le richieste di approvazione
-- ricordano la versione in vigore quando si sono aperte: alla chiusura gli esiti si leggono
-- da quella versione, così una richiesta già aperta resta con le regole di prima.

alter table approval_policies add column version integer not null default 1 check (version > 0);
alter table approval_policies add column updated_at timestamptz;
alter table approval_policies add column updated_by uuid;
alter table approval_policies add constraint approval_policies_updated_by_fk
  foreign key (tenant_id, updated_by) references members (tenant_id, id) on delete set null (updated_by);
create index on approval_policies (tenant_id, updated_by) where updated_by is not null;

-- Versioni sostituite di una politica: una riga per versione, scritta quando la versione
-- successiva la rimpiazza. created_*: chi aveva scritto quella versione (nullo per la prima,
-- nata con il modulo); replaced_*: chi l'ha sostituita e quando.
create table approval_policy_versions (
  tenant_id uuid not null references tenants(id) on delete cascade,
  policy_id uuid not null,
  version integer not null check (version > 0),
  name text not null,
  rules jsonb not null,
  created_by uuid,
  created_at timestamptz,
  replaced_by uuid,
  replaced_at timestamptz not null default now(),
  primary key (tenant_id, policy_id, version),
  foreign key (tenant_id, policy_id) references approval_policies (tenant_id, id) on delete cascade,
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by),
  foreign key (tenant_id, replaced_by) references members (tenant_id, id) on delete set null (replaced_by)
);
create index on approval_policy_versions (tenant_id, created_by) where created_by is not null;
create index on approval_policy_versions (tenant_id, replaced_by) where replaced_by is not null;
select enable_tenant_rls('approval_policy_versions');

-- Versione della politica in vigore quando la richiesta si è aperta (nulla per le richieste
-- nate prima di questa migrazione: per quelle valgono le regole attuali).
alter table approval_requests add column policy_version integer;
