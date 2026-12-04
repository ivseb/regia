-- Renovate governato e campagne con ricette (DevSecOps, passo 5).
--
-- Renovate: la sicurezza decide una politica per criticità dell'applicazione (giorni di
-- stabilità di una versione prima di proporla, cosa si unisce da sé, raggruppamenti, orari,
-- divieto degli override proposti dal robot). Regia ne ricava in modo deterministico il
-- renovate.json di ogni servizio, con i pacchetti bloccati dalle correzioni in corso, e lo
-- confronta con quello presente nel repository (letto dal connettore o mandato dal CI). La
-- scrittura verso i repository passa solo da una pull request (renovate_proposals).
-- Gli aggiornamenti in attesa (le pull request aperte dal robot) arrivano dal CI nel contratto
-- neutro (dependency_updates): Regia segnala quelli che toccano un pacchetto bloccato o che
-- introducono un override.
--
-- Campagne: la stessa CVE (o lo stesso pacchetto) su più servizi, aperta dalla sicurezza, con
-- una scadenza, un responsabile e una ricetta riusabile (la strada consigliata). I bersagli e
-- il loro avanzamento non si salvano: si calcolano ogni volta da finding, correzioni e rilasci.

create table renovate_policy (
  tenant_id uuid not null references tenants(id) on delete cascade primary key,
  policy jsonb not null,
  updated_by uuid,
  updated_at timestamptz not null default now(),
  foreign key (tenant_id, updated_by) references members (tenant_id, id) on delete set null (updated_by)
);
select enable_tenant_rls('renovate_policy');

-- La configurazione di Renovate presente nel repository, l'ultima letta.
create table renovate_repo_configs (
  tenant_id uuid not null,
  service_id uuid not null,
  path text not null default 'renovate.json' check (length(path) between 1 and 300),
  content text not null check (length(content) <= 200000),
  source text not null check (source in ('ci','connector')),
  read_at timestamptz not null,
  primary key (tenant_id, service_id),
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade
);
select enable_tenant_rls('renovate_repo_configs');

-- Aggiornamenti delle dipendenze proposti dal robot (Renovate o simili), come li manda il CI.
-- Ogni invio è l'elenco completo di quelli aperti per il servizio: chi manca si chiude.
create table dependency_updates (
  tenant_id uuid not null,
  id uuid not null default gen_random_uuid(),
  service_id uuid not null,
  ref text not null check (length(ref) between 1 and 300),
  engine text not null default '',
  title text not null default '',
  url text,
  update_type text not null default 'other' check (update_type in ('patch','minor','major','digest','pin','lockfile','other')),
  -- [{name, from, to, dep_type}]
  packages jsonb not null default '[]',
  -- l'aggiornamento scrive un override (overrides, resolutions…)
  override boolean not null default false,
  automerge boolean not null default false,
  opened_at timestamptz not null,
  seen_at timestamptz not null,
  closed_at timestamptz,
  primary key (tenant_id, id),
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade
);
create unique index dependency_updates_ref_uq on dependency_updates (tenant_id, service_id, ref);
create index dependency_updates_open_idx on dependency_updates (tenant_id, service_id) where closed_at is null;
select enable_tenant_rls('dependency_updates');

-- Le pull request della configurazione proposte da Regia (mai scritture sul ramo principale).
create table renovate_proposals (
  tenant_id uuid not null,
  id uuid not null default gen_random_uuid(),
  service_id uuid not null,
  repository text not null,
  path text not null,
  branch text not null,
  pr_number integer,
  pr_url text,
  created_by uuid,
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade,
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by)
);
create index on renovate_proposals (tenant_id, service_id, created_at desc);
select enable_tenant_rls('renovate_proposals');

-- Ricette: la strada consigliata per correggere un pacchetto, riusabile tra campagne.
create table vuln_recipes (
  tenant_id uuid not null,
  id uuid not null default gen_random_uuid(),
  number integer not null,
  package text not null check (length(package) between 1 and 300),
  safe_version text not null default '' check (length(safe_version) <= 120),
  strategy text not null check (strategy in ('lockfile','direct','parent','major','override','base_image','os_packages','remove')),
  parent text not null default '' check (length(parent) <= 300),
  notes text not null default '' check (length(notes) <= 4000),
  created_by uuid,
  created_at timestamptz not null,
  updated_by uuid,
  updated_at timestamptz not null,
  primary key (tenant_id, id),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by),
  foreign key (tenant_id, updated_by) references members (tenant_id, id) on delete set null (updated_by)
);
create unique index vuln_recipes_number_uq on vuln_recipes (tenant_id, number);
create index on vuln_recipes (tenant_id, lower(package));
select enable_tenant_rls('vuln_recipes');

create table vuln_campaigns (
  tenant_id uuid not null,
  id uuid not null default gen_random_uuid(),
  number integer not null,
  title text not null check (length(title) between 1 and 200),
  cve text not null default '' check (length(cve) <= 100),
  package text not null default '' check (length(package) <= 300),
  recipe_id uuid,
  due_at timestamptz not null,
  owner_id uuid,
  -- Correzione a monte: una libreria interna condivisa. I bersagli che la usano (la trovano
  -- nello SBOM con upstream_package) aspettano che la versione corretta sia rilasciata.
  upstream_service_id uuid,
  upstream_package text not null default '' check (length(upstream_package) <= 300),
  upstream_version text not null default '' check (length(upstream_version) <= 120),
  status text not null default 'open' check (status in ('open','closed')),
  created_by uuid,
  created_at timestamptz not null,
  closed_at timestamptz,
  closed_by uuid,
  close_note text not null default '' check (length(close_note) <= 2000),
  check (cve <> '' or package <> ''),
  primary key (tenant_id, id),
  foreign key (tenant_id, recipe_id) references vuln_recipes (tenant_id, id) on delete set null (recipe_id),
  foreign key (tenant_id, owner_id) references members (tenant_id, id) on delete set null (owner_id),
  foreign key (tenant_id, upstream_service_id) references services (tenant_id, id) on delete set null (upstream_service_id),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by),
  foreign key (tenant_id, closed_by) references members (tenant_id, id) on delete set null (closed_by)
);
create unique index vuln_campaigns_number_uq on vuln_campaigns (tenant_id, number);
create index on vuln_campaigns (tenant_id, status, due_at);
create index on vuln_campaigns (tenant_id, cve);
create index on vuln_campaigns (tenant_id, recipe_id);
create index on vuln_campaigns (tenant_id, owner_id);
create index on vuln_campaigns (tenant_id, upstream_service_id);
select enable_tenant_rls('vuln_campaigns');
