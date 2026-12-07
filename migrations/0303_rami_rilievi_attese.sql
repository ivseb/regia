-- Il nuovo DevSecOps: gli eventi che mancavano (docs/devsecops-api.md).
--
-- Le esecuzioni in corso, le versioni candidate e le installazioni in attesa hanno una tabella propria: sono
-- fatti non ancora avvenuti. In check_runs, releases e deployments restano solo quelli avvenuti, così
-- metriche, certificazioni e «che cosa gira» non cambiano significato.

-- ---------------------------------------------------------------------
-- 1. Rami e pull request: una riga per ramo
-- ---------------------------------------------------------------------
-- Niente autore: si seguono i rami, non le persone.
create table branches (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  service_id uuid not null,
  ref text not null check (length(ref) between 1 and 200),
  kind text not null default 'branch' check (kind in ('branch', 'pull_request')),
  number integer check (number > 0),
  title text not null default '' check (length(title) <= 300),
  target text not null default '',
  state text not null default 'open' check (state in ('open', 'draft', 'merged', 'closed', 'deleted')),
  origin text not null default 'person' check (origin in ('person', 'bot')),
  commit text not null default '',
  ahead integer check (ahead >= 0),
  behind integer check (behind >= 0),
  is_default boolean not null default false,
  -- L'ambiente che il ramo alimenta, se la pipeline lo dice.
  environment text not null default '',
  url text,
  opened_at timestamptz,
  last_at timestamptz not null,
  -- event: detto da un evento branches. connector: letto da un connettore. seen: dedotto da controlli e analisi.
  source text not null default 'event' check (source in ('event', 'connector', 'seen')),
  received_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade
);
create unique index branches_uq on branches (tenant_id, service_id, ref);
create index on branches (tenant_id, state, last_at desc);
select enable_tenant_rls('branches');

-- Dopo quanti giorni senza attività un ramo esce dalla vista (non vale per il principale, i duraturi e quelli legati a un ambiente).
alter table devsecops_settings add column branch_days integer not null default 30 check (branch_days between 1 and 365);

-- ---------------------------------------------------------------------
-- 2. Pipeline: in corso, e con la pull request e la destinazione
-- ---------------------------------------------------------------------
alter table check_runs add column target text not null default '', add column pull_request integer;

create table check_runs_active (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  service_id uuid not null,
  commit text not null,
  run_id text not null default '',
  ref text not null default '',
  url text,
  status text not null check (status in ('queued', 'running')),
  checks jsonb not null default '[]',
  at timestamptz not null,
  received_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade
);
create unique index check_runs_active_uq on check_runs_active (tenant_id, service_id, commit, run_id);
create index on check_runs_active (tenant_id, service_id, ref, at desc);
select enable_tenant_rls('check_runs_active');

-- ---------------------------------------------------------------------
-- 3. Versioni candidate e installazioni in attesa
-- ---------------------------------------------------------------------
create table release_candidates (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  service_id uuid not null,
  version text not null check (length(version) between 1 and 200),
  state text not null check (state in ('candidate', 'approved', 'withdrawn')),
  commit text not null default '',
  change_id uuid,
  approved_by text,
  approved_at timestamptz,
  pull_request text,
  url text,
  checks jsonb not null default '[]',
  planned_for timestamptz,
  at timestamptz not null,
  received_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade,
  foreign key (tenant_id, change_id) references changes (tenant_id, id) on delete set null (change_id)
);
create unique index release_candidates_uq on release_candidates (tenant_id, service_id, lower(version));
create index on release_candidates (tenant_id, change_id);
select enable_tenant_rls('release_candidates');

-- Quando è previsto che il rilascio arrivi in produzione, se la pipeline lo dice; una versione ritirata non conta più.
alter table releases add column planned_for timestamptz, add column withdrawn_at timestamptz;
-- provisional: il numero definitivo deve ancora arrivare. kind version: non è un change di un altro sistema, è
-- la certificazione di una versione che non ne ha uno.
alter table changes add column provisional boolean not null default false,
  add column kind text not null default 'change' check (kind in ('change', 'version'));

create table deployments_waiting (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  service_id uuid not null,
  environment_id uuid not null,
  version text not null check (length(version) between 1 and 200),
  source text not null default 'pipeline' check (source in ('gitops', 'pipeline', 'manual')),
  external_ref text not null default '',
  change_id uuid,
  requested_by text,
  approved_by text,
  approved_at timestamptz,
  note text not null default '' check (length(note) <= 300),
  at timestamptz not null,
  received_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade,
  foreign key (tenant_id, environment_id) references environments (tenant_id, id) on delete cascade,
  foreign key (tenant_id, change_id) references changes (tenant_id, id) on delete set null (change_id)
);
-- Una sola attesa per servizio e ambiente: la più recente è quella che conta.
create unique index deployments_waiting_uq on deployments_waiting (tenant_id, service_id, environment_id);
create index on deployments_waiting (tenant_id, environment_id);
create index on deployments_waiting (tenant_id, change_id);
select enable_tenant_rls('deployments_waiting');

-- ---------------------------------------------------------------------
-- 4. Ambienti temporanei, salute, ultimo segnale
-- ---------------------------------------------------------------------
alter table environments add column temporary boolean not null default false, add column branch text not null default '',
  add column expires_at timestamptz;
alter table installations add column health text not null default '' check (health in ('', 'healthy', 'degraded', 'unknown')),
  add column signal_at timestamptz;
update installations i set signal_at = (select max(d.received_at) from deployments d
  where d.tenant_id = i.tenant_id and d.service_id = i.service_id and d.environment_id = i.environment_id);

-- ---------------------------------------------------------------------
-- 5. Analisi: commit e destinazione; rilievi del codice, segreti, configurazione, licenze
-- ---------------------------------------------------------------------
alter table vuln_reports add column commit text not null default '', add column target text not null default '';

-- Un rilievo segue lo stesso percorso delle vulnerabilità (scadenze, team, eccezioni, chiusura).
alter table findings add column category text not null default 'vulnerability'
  check (category in ('vulnerability', 'secret', 'code', 'config', 'license'));
create index on findings (tenant_id, service_id, category) where category <> 'vulnerability';

-- Ogni analisi ricorda le impronte che ha trovato: serve a chiudere ciò che sparisce e a confrontare i rami.
create table code_scans (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  service_id uuid not null,
  category text not null check (category in ('secret', 'code', 'config', 'license')),
  scanner text not null,
  branch text not null default '',
  version text not null default '',
  commit text not null default '',
  fingerprints text[] not null default '{}',
  scanned_at timestamptz not null,
  received_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade
);
create unique index code_scans_uq on code_scans (tenant_id, service_id, category, scanner, branch, version);
select enable_tenant_rls('code_scans');

-- ---------------------------------------------------------------------
-- 6. Il percorso dichiarato e le azioni nuove
-- ---------------------------------------------------------------------
-- [{"name": "main", "kind": "branch", "ref": "main"}, ...]. Vuoto: Regia lo ricava dagli altri eventi.
alter table services add column stages jsonb not null default '[]';

alter table ops_actions drop constraint ops_actions_kind_check;
alter table ops_actions add constraint ops_actions_kind_check check (kind in ('rescan', 'prepare_fix', 'renovate',
  'rerun', 'rebuild_image', 'close_update', 'merge_update', 'prepare_release', 'remove_environment'));
alter table ops_requests drop constraint ops_requests_kind_check;
alter table ops_requests add constraint ops_requests_kind_check check (kind in ('rescan', 'prepare_fix', 'renovate',
  'rerun', 'rebuild_image', 'close_update', 'merge_update', 'prepare_release', 'remove_environment'));
-- release: chi gestisce i rilasci, per le azioni con il permesso a parte.
alter table ops_requests drop constraint ops_requests_via_check;
alter table ops_requests add constraint ops_requests_via_check check (via in ('team', 'security', 'supplier', 'release'));

-- ---------------------------------------------------------------------
-- 7. I rami che Regia ha già visto negli ultimi 90 giorni
-- ---------------------------------------------------------------------
-- Chi è già collegato non deve cambiare nulla: il pannello Sviluppo parte da ciò che c'è.
insert into branches (tenant_id, service_id, ref, commit, last_at, source)
select tenant_id, service_id, ref, (array_agg(commit order by at desc))[1], max(at), 'seen' from (
  select tenant_id, service_id, left(regexp_replace(branch, '^refs/heads/', ''), 200) as ref, '' as commit, scanned_at as at
  from vuln_reports where branch <> ''
  union all
  select tenant_id, service_id, left(regexp_replace(ref, '^refs/heads/', ''), 200), commit, at from check_runs where coalesce(ref, '') <> ''
) x
where at > now() - interval '90 days' and ref <> '' and ref !~ '^refs/' and ref !~ '^v?[0-9]+(\.[0-9]+)+'
group by tenant_id, service_id, ref;
