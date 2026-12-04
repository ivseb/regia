-- Operazioni idempotenti fuori produzione (DevSecOps, passo 4).
--
-- Regia può AVVIARE nel CI un elenco chiuso di azioni consentite (rilanciare l'analisi di un
-- servizio, preparare la correzione di una vulnerabilità), mai scrivere codice e mai toccare la
-- produzione: la produzione passa solo dal cancello di rilascio. Ogni azione del catalogo dice su
-- quale motore gira (GitHub, GitLab o il motore simulato della demo), quale file del workflow o
-- della pipeline avvia e su quale ref, fissato qui e non dalla richiesta. La sicurezza approva il
-- contenuto preciso del file (lo SHA del blob): se il file cambia nel repository, l'azione si
-- blocca finché non lo riapprova. La credenziale per avviare è separata da quella di lettura del
-- connettore e facoltativa: senza, Regia lì può solo leggere. Le richieste sono idempotenti
-- (la stessa azione con gli stessi parametri sullo stesso servizio restituisce quella in corso)
-- e limitate per servizio e per organizzazione; quelle respinte restano nella cronologia.

create table ops_settings (
  tenant_id uuid not null references tenants(id) on delete cascade primary key,
  per_service_hour integer not null default 6 check (per_service_hour between 1 and 1000),
  per_tenant_hour integer not null default 60 check (per_tenant_hour between 1 and 10000),
  -- entro questa finestra una richiesta uguale già riuscita si restituisce invece di ripeterla
  window_minutes integer not null default 30 check (window_minutes between 0 and 1440),
  updated_by uuid,
  updated_at timestamptz not null default now(),
  foreign key (tenant_id, updated_by) references members (tenant_id, id) on delete set null (updated_by)
);
select enable_tenant_rls('ops_settings');

-- Il catalogo delle azioni consentite.
create table ops_actions (
  tenant_id uuid not null,
  id uuid not null default gen_random_uuid(),
  kind text not null check (kind in ('rescan','prepare_fix')),
  name text not null check (length(name) between 1 and 120),
  engine text not null check (engine in ('github','gitlab','simulated')),
  integration_id uuid,
  -- il file del workflow (GitHub) o della pipeline (GitLab) e il ref su cui gira
  workflow text not null check (length(workflow) between 1 and 300),
  ref text not null check (length(ref) between 1 and 200),
  -- solo per il motore simulato: la «versione» del file nel repository finto
  revision integer not null default 1 check (revision between 1 and 1000000),
  -- credenziale di avvio, cifrata con la chiave applicativa; mai restituita
  trigger_secret_enc bytea,
  trigger_set_at timestamptz,
  enabled boolean not null default true,
  created_by uuid,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, integration_id) references integrations (tenant_id, id) on delete set null (integration_id),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by)
);
create unique index ops_actions_name_uq on ops_actions (tenant_id, lower(name));
create index on ops_actions (tenant_id, integration_id);
select enable_tenant_rls('ops_actions');

-- Gli SHA del file approvati dalla sicurezza: l'azione gira solo su questi contenuti.
create table ops_action_shas (
  tenant_id uuid not null,
  action_id uuid not null,
  sha text not null check (sha ~ '^[0-9a-f]{40}([0-9a-f]{24})?$'),
  note text not null default '' check (length(note) <= 2000),
  approved_by uuid,
  approved_at timestamptz not null,
  primary key (tenant_id, action_id, sha),
  foreign key (tenant_id, action_id) references ops_actions (tenant_id, id) on delete cascade,
  foreign key (tenant_id, approved_by) references members (tenant_id, id) on delete set null (approved_by)
);
select enable_tenant_rls('ops_action_shas');

-- L'ultimo SHA del file visto per servizio (alla verifica della sicurezza o a una richiesta).
create table ops_file_states (
  tenant_id uuid not null,
  action_id uuid not null,
  service_id uuid not null,
  sha text not null default '',
  error text not null default '',
  checked_at timestamptz not null,
  primary key (tenant_id, action_id, service_id),
  foreign key (tenant_id, action_id) references ops_actions (tenant_id, id) on delete cascade,
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade
);
create index on ops_file_states (tenant_id, service_id);
select enable_tenant_rls('ops_file_states');

-- Le richieste: chi, quando, quale azione, con quali parametri (solo riferimenti a oggetti di
-- Regia), su quale servizio, con quale esito e il link all'esecuzione.
create table ops_requests (
  tenant_id uuid not null,
  id uuid not null default gen_random_uuid(),
  number integer not null,
  action_id uuid,
  kind text not null check (kind in ('rescan','prepare_fix')),
  service_id uuid not null,
  application_element_id uuid,
  finding_id uuid,
  cve text not null default '',
  package text not null default '',
  environment_id uuid,
  environment text not null default '',
  params jsonb not null default '{}',
  params_key text not null,
  status text not null check (status in ('checking','running','succeeded','failed','blocked','rejected')),
  -- perché respinta, bloccata o fallita (codice), e il dettaglio a parole
  reason text not null default '' check (reason in ('','production','rate_service','rate_tenant','sha_changed','engine_error','ci')),
  detail text not null default '' check (length(detail) <= 2000),
  engine text not null default '',
  sha text not null default '',
  run_id text not null default '',
  run_url text,
  -- il ref che il correttore userà: un resoconto con questo ref si collega alla richiesta
  expected_ref text not null default '',
  fix_attempt_id uuid,
  requested_by uuid,
  via text not null default 'team' check (via in ('team','security','supplier')),
  created_at timestamptz not null,
  updated_at timestamptz not null,
  finished_at timestamptz,
  primary key (tenant_id, id),
  foreign key (tenant_id, action_id) references ops_actions (tenant_id, id) on delete set null (action_id),
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade,
  foreign key (tenant_id, application_element_id) references elements (tenant_id, id) on delete set null (application_element_id),
  foreign key (tenant_id, finding_id) references findings (tenant_id, id) on delete set null (finding_id),
  foreign key (tenant_id, environment_id) references environments (tenant_id, id) on delete set null (environment_id),
  foreign key (tenant_id, fix_attempt_id) references fix_attempts (tenant_id, id) on delete set null (fix_attempt_id),
  foreign key (tenant_id, requested_by) references members (tenant_id, id) on delete set null (requested_by)
);
create unique index ops_requests_number_uq on ops_requests (tenant_id, number);
create index on ops_requests (tenant_id, service_id, kind, params_key, created_at desc);
create index on ops_requests (tenant_id, created_at desc);
create index on ops_requests (tenant_id, status);
create index on ops_requests (tenant_id, finding_id);
create index on ops_requests (tenant_id, application_element_id);
create index on ops_requests (tenant_id, service_id, expected_ref);
select enable_tenant_rls('ops_requests');
