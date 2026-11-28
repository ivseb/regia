-- Gestione dei test, ondata 4: migrazione da ALM/Quality Center con lo storico
-- (docs/sviluppo/test-management.md).
--
-- Una migrazione legge un progetto ALM (con l'integrazione del connettore in lettura) e scrive
-- nella gestione dei test di Regia:
--   Test Plan     → cartelle (test_folders) e casi di test (elementi «test_case») con i passi;
--   Test Lab      → test set di origine «import» (cicli chiusi), test pianificati, esecuzioni
--                   con l'esito dei passi (test_run_steps);
--   difetti       → test_defects di origine «import»; quelli aperti anche come bug di Regia;
--   allegati      → link ad ALM (non si copiano i file).
-- Ogni riga importata ha source_key «alm:<integrazione>/<dominio>/<progetto>/<collezione>/<id>»:
-- rieseguire la migrazione aggiorna senza duplicare, e annullarla toglie tutto ciò che ha
-- quel prefisso.

create table alm_imports (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  integration_id uuid not null,
  domain text not null check (length(domain) between 1 and 100),
  project text not null check (length(project) between 1 and 100),
  space_id uuid not null,
  application_id uuid,
  options jsonb not null default '{}',     -- {history_from, runs, run_steps, defects, users: {login: member_id}}
  status text not null default 'queued' check (status in ('queued', 'running', 'done', 'failed', 'cancelled', 'rolled_back')),
  phase text not null default '' check (length(phase) <= 40),
  counts jsonb not null default '{}',
  error text not null default '' check (length(error) <= 2000),
  created_by uuid,
  created_at timestamptz not null default now(),
  started_at timestamptz,
  finished_at timestamptz,
  primary key (tenant_id, id),
  foreign key (tenant_id, integration_id) references integrations (tenant_id, id) on delete cascade,
  foreign key (tenant_id, space_id) references spaces (tenant_id, id) on delete cascade,
  foreign key (tenant_id, application_id) references elements (tenant_id, id) on delete set null (application_id),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by)
);
create index on alm_imports (tenant_id, integration_id);
create index on alm_imports (tenant_id, space_id);
create index on alm_imports (tenant_id, application_id);
create index on alm_imports (tenant_id, created_by);
create index alm_imports_active_idx on alm_imports (status) where status in ('queued', 'running');
select enable_tenant_rls('alm_imports');

-- Allegati rimasti in ALM: link e metadati, sul caso e sull'esecuzione.
alter table ext_test_case add column links jsonb not null default '[]' check (jsonb_typeof(links) = 'array');
alter table test_runs add column links jsonb not null default '[]' check (jsonb_typeof(links) = 'array');

-- Ricerca delle righe di una migrazione per prefisso della chiave.
create index test_sets_source_prefix_idx on test_sets (tenant_id, source_key text_pattern_ops) where origin = 'import';
create index test_runs_source_prefix_idx on test_runs (tenant_id, source_key text_pattern_ops) where origin = 'import';
create index test_defects_source_prefix_idx on test_defects (tenant_id, source_key text_pattern_ops) where origin = 'import';
