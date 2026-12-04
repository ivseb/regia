-- Correzioni delle vulnerabilità giudicate (DevSecOps, passo 3).
--
-- Il correttore (lo strumento del CI che prepara la correzione, o una persona) manda a Regia un
-- resoconto del tentativo nel contratto neutro: quali librerie ha mosso e con quale strada,
-- i controlli prima e dopo, le prove, la copertura, le CVE che dichiara corrette. Regia non
-- rifà il lavoro del correttore: applica una politica configurabile che trasforma il
-- resoconto in un verdetto (verde, giallo, rosso), ricontrolla da sé ciò che può leggere
-- (la scansione e lo SBOM della nuova versione) e chiede la firma per il giallo e il rosso.
-- Il cancello di rilascio blocca la versione finché la firma non c'è. Una correzione che
-- rompe si ritira: conta tra le «correzioni ritirate», accanto alle chiuse in fretta.

create table fix_policy (
  tenant_id uuid not null references tenants(id) on delete cascade primary key,
  policy jsonb not null,
  updated_by uuid,
  updated_at timestamptz not null default now(),
  foreign key (tenant_id, updated_by) references members (tenant_id, id) on delete set null (updated_by)
);
select enable_tenant_rls('fix_policy');

create table fix_attempts (
  tenant_id uuid not null,
  id uuid not null default gen_random_uuid(),
  number integer not null,
  service_id uuid not null,
  application_element_id uuid,
  -- identificativo del tentativo nel CI: lo stesso ref aggiorna lo stesso tentativo
  ref text not null check (length(ref) between 1 and 300),
  base_version text not null default '',
  version text not null default '',
  status text not null check (status in ('proposed','ready','merged','released','failed','abandoned','withdrawn')),
  engine text not null default '',
  url text,
  branch text not null default '',
  summary text not null default '',
  strategy text not null default 'none',
  verdict text not null default 'green' check (verdict in ('green','yellow','red')),
  -- motivi del verdetto e del ricontrollo: [{level, code, text}]
  reasons jsonb not null default '[]',
  recheck text not null default 'pending' check (recheck in ('pending','ok','mismatch','na')),
  checks jsonb not null default '[]',
  tests_before integer,
  tests_after integer,
  coverage_before real,
  coverage_after real,
  code_files integer,
  code_lines integer,
  fixed text[] not null default '{}',
  remaining text[] not null default '{}',
  -- override presenti nei file dopo la correzione (null: il resoconto non lo dice)
  overrides text[],
  -- livello già approvato (green = niente da firmare); se il verdetto sale, serve una firma nuova
  approved_level text not null default 'green' check (approved_level in ('green','yellow','red')),
  approval_asked_at timestamptz,
  approval_decided_at timestamptz,
  rejected boolean not null default false,
  first_at timestamptz not null,
  updated_at timestamptz not null,
  released_at timestamptz,
  withdrawn_at timestamptz,
  withdrawn_by uuid,
  withdraw_note text not null default '',
  primary key (tenant_id, id),
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade,
  foreign key (tenant_id, application_element_id) references elements (tenant_id, id) on delete set null (application_element_id),
  foreign key (tenant_id, withdrawn_by) references members (tenant_id, id) on delete set null (withdrawn_by)
);
create unique index fix_attempts_number_uq on fix_attempts (tenant_id, number);
create unique index fix_attempts_ref_uq on fix_attempts (tenant_id, service_id, ref);
create index on fix_attempts (tenant_id, service_id, lower(version));
create index on fix_attempts (tenant_id, application_element_id);
create index on fix_attempts (tenant_id, status, verdict);
select enable_tenant_rls('fix_attempts');

-- Le librerie mosse, con la strada: lockfile (dentro gli intervalli), direct (dipendenza
-- diretta, stessa major), parent (il padre che include la transitiva), major (nuova major),
-- override (forzatura di una transitiva), base_image (patch dell'immagine di base),
-- os_packages (pacchetti del sistema operativo), remove (tolta). undeclared: vista dal
-- ricontrollo sugli SBOM ma non dichiarata dal correttore.
create table fix_attempt_changes (
  tenant_id uuid not null,
  attempt_id uuid not null,
  position integer not null,
  package text not null check (length(package) between 1 and 300),
  from_version text not null default '',
  to_version text not null default '',
  strategy text not null check (strategy in ('lockfile','direct','parent','major','override','base_image','os_packages','remove','undeclared')),
  parent text not null default '',
  layer text not null default 'app' check (layer in ('app','image')),
  primary key (tenant_id, attempt_id, position),
  foreign key (tenant_id, attempt_id) references fix_attempts (tenant_id, id) on delete cascade
);
select enable_tenant_rls('fix_attempt_changes');

-- Le vulnerabilità che il tentativo dichiara di correggere (per servizio e CVE).
create table fix_attempt_findings (
  tenant_id uuid not null,
  attempt_id uuid not null,
  finding_id uuid not null,
  primary key (tenant_id, attempt_id, finding_id),
  foreign key (tenant_id, attempt_id) references fix_attempts (tenant_id, id) on delete cascade,
  foreign key (tenant_id, finding_id) references findings (tenant_id, id) on delete cascade
);
create index on fix_attempt_findings (tenant_id, finding_id);
select enable_tenant_rls('fix_attempt_findings');

-- Le firme sul giallo e sul rosso. Il rosso può chiederne due di persone diverse.
create table fix_attempt_decisions (
  tenant_id uuid not null,
  id uuid not null default gen_random_uuid(),
  attempt_id uuid not null,
  member_id uuid,
  decision text not null check (decision in ('approved','rejected')),
  level text not null check (level in ('yellow','red')),
  note text not null default '' check (length(note) <= 2000),
  at timestamptz not null,
  primary key (tenant_id, id),
  foreign key (tenant_id, attempt_id) references fix_attempts (tenant_id, id) on delete cascade,
  foreign key (tenant_id, member_id) references members (tenant_id, id) on delete set null (member_id)
);
create index on fix_attempt_decisions (tenant_id, attempt_id, at);
select enable_tenant_rls('fix_attempt_decisions');

-- Debito degli override: aperto quando una correzione con override arriva nel ramo principale,
-- chiuso solo quando un resoconto successivo dice che l'override non c'è più nei file.
create table fix_overrides (
  tenant_id uuid not null,
  id uuid not null default gen_random_uuid(),
  service_id uuid not null,
  package text not null,
  opened_by uuid,
  opened_at timestamptz not null,
  closed_by uuid,
  closed_at timestamptz,
  primary key (tenant_id, id),
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade,
  foreign key (tenant_id, opened_by) references fix_attempts (tenant_id, id) on delete set null (opened_by),
  foreign key (tenant_id, closed_by) references fix_attempts (tenant_id, id) on delete set null (closed_by)
);
create unique index fix_overrides_open_uq on fix_overrides (tenant_id, service_id, lower(package)) where closed_at is null;
select enable_tenant_rls('fix_overrides');
