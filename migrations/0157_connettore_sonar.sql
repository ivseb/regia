-- Connettore SonarQube Server / SonarQube Cloud in sola lettura (DevSecOps): stato del quality
-- gate e metriche principali dei progetti Sonar, per la scheda dell'applicazione, i fatti delle
-- condizioni e la regola «Qualità del codice» del gate di rilascio.
--
-- Riusa le tabelle generiche dei connettori (0025): integrations (kind «sonar», token cifrato in
-- secret_enc), connector_repositories (un progetto Sonar per riga, external_id = chiave del
-- progetto, con proposta e conferma dell'applicazione), connector_sync_state e
-- connector_sync_runs.
--
-- code_quality tiene l'ultima lettura di ogni progetto associato (una riga per progetto: si
-- sovrascrive a ogni sincronizzazione, lo storico delle analisi resta in Sonar). L'applicazione
-- non si copia qui: è quella confermata del progetto in connector_repositories, così cambiare
-- l'associazione vale subito.
--
-- Le vulnerabilità di Sonar sono solo un numero: non entrano nel registro delle vulnerabilità.

alter table integrations drop constraint integrations_kind_check;
alter table integrations add constraint integrations_kind_check
  check (kind in ('github','gitlab','gitea','servicenow','alm','sonar','bitbucket','azure_devops','jenkins','generic'));

create table code_quality (
  tenant_id uuid not null references tenants(id) on delete cascade,
  repository_id uuid not null,                -- il progetto Sonar (connector_repositories)
  integration_id uuid not null,
  project_key text not null check (length(project_key) between 1 and 400),
  branch text not null default '' check (length(branch) <= 255),   -- ramo letto ('' = principale)
  -- Stato del quality gate: ok, warn (versioni vecchie), error, none (nessun gate o mai analizzato).
  gate_status text not null check (gate_status in ('ok', 'warn', 'error', 'none')),
  -- [{metric, status, comparator, threshold, actual}], come le dà Sonar.
  conditions jsonb not null default '[]',
  bugs integer check (bugs is null or bugs >= 0),
  vulnerabilities integer check (vulnerabilities is null or vulnerabilities >= 0),
  hotspots integer check (hotspots is null or hotspots >= 0),        -- security hotspot da rivedere
  code_smells integer check (code_smells is null or code_smells >= 0),
  coverage numeric(5,1) check (coverage is null or coverage between 0 and 100),
  duplications numeric(5,1) check (duplications is null or duplications between 0 and 100),
  reliability_rating text check (reliability_rating is null or reliability_rating in ('A','B','C','D','E')),
  security_rating text check (security_rating is null or security_rating in ('A','B','C','D','E')),
  maintainability_rating text check (maintainability_rating is null or maintainability_rating in ('A','B','C','D','E')),
  security_review_rating text check (security_review_rating is null or security_review_rating in ('A','B','C','D','E')),
  lines_of_code integer check (lines_of_code is null or lines_of_code >= 0),
  analysis_at timestamptz,                    -- ultima analisi del ramo letto
  url text not null default '' check (length(url) <= 1000),
  read_at timestamptz not null default now(),
  primary key (tenant_id, repository_id),
  foreign key (tenant_id, repository_id) references connector_repositories (tenant_id, id) on delete cascade,
  foreign key (tenant_id, integration_id) references integrations (tenant_id, id) on delete cascade
);
create index on code_quality (tenant_id, integration_id);
select enable_tenant_rls('code_quality');
