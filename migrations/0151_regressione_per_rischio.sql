-- Regressione per rischio (docs/sviluppo/test-management.md «Regressione per rischio» e
-- docs/sviluppo/commit-elementi.md «File cambiati»).
--
-- 1. File cambiati dai commit legati agli elementi: percorso, stato e righe aggiunte e tolte,
--    mai il contenuto. Li scrivono i connettori GitHub e Gitea e l'API di push dei commit, al
--    massimo 300 file per commit (contract.MaxCommitFiles). Appartengono al commit (servizio e
--    sha), non all'elemento: più elementi citati dallo stesso commit condividono i file.
create table element_commit_files (
  tenant_id uuid not null references tenants(id) on delete cascade,
  service_id uuid not null,
  sha text not null check (length(sha) between 1 and 64),
  path text not null check (length(path) between 1 and 1000),
  status text not null default 'modified' check (status in ('added','modified','removed','renamed')),
  -- Nulle quando il fornitore non le dà (Gitea dà solo percorso e stato).
  additions integer check (additions is null or additions >= 0),
  deletions integer check (deletions is null or deletions >= 0),
  created_at timestamptz not null default now(),
  primary key (tenant_id, service_id, sha, path),
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade
);
create index on element_commit_files (tenant_id, path);
select enable_tenant_rls('element_commit_files');

-- 2. Casi proposti per la regressione di un ciclo di test (funzione «regressione»). Regia calcola
--    i candidati e il punteggio senza AI (reasons: [{kind, text, ref}]); l'AI, se accesa, ordina e
--    spiega in una riga (ai_reason, ai = true). La persona sceglie quali aggiungere al ciclo. Le
--    proposte le vede solo chi le ha chieste; una nuova richiesta per lo stesso ciclo supera quelle
--    ancora aperte. Gli esiti delle proposte ordinate dall'AI contano nella resa delle proposte.
create table test_regression_proposals (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  cycle_id uuid not null,
  case_id uuid not null,
  position integer not null default 0,
  score integer not null default 0,
  reasons jsonb not null default '[]',
  ai boolean not null default false,
  ai_reason text not null default '' check (length(ai_reason) <= 500),
  -- accepted: aggiunto al ciclo; failed: scelto ma non aggiunto.
  status text not null default 'proposed' check (status in ('proposed','accepted','discarded','superseded','failed')),
  error text check (error is null or length(error) <= 1000),
  created_by uuid not null,
  created_at timestamptz not null default now(),
  decided_at timestamptz,
  primary key (tenant_id, id),
  foreign key (tenant_id, cycle_id) references test_sets (tenant_id, id) on delete cascade,
  foreign key (tenant_id, case_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete cascade
);
create index on test_regression_proposals (tenant_id, cycle_id, created_by) where status = 'proposed';
create index on test_regression_proposals (tenant_id, created_at);
select enable_tenant_rls('test_regression_proposals');
