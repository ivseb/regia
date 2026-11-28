-- Gestione dei test, ondata 1: il piano dei test (docs/sviluppo/test-management.md).
--
-- Un caso di test è un elemento del motore di tipo «test_case» (campi, processo, storia,
-- ricerca, collegamenti e AI come ogni elemento). Qui stanno:
--   test_folders        le cartelle del piano, ad albero, per spazio;
--   ext_test_case       l'estensione del caso: cartella, applicazione, manuale o automatico,
--                       precondizioni e passi (azione, risultato atteso, dati);
--   test_case_versions  le versioni dei passi: ogni modifica di passi o precondizioni ne
--                       aggiunge una; un'esecuzione ricorda la versione che ha eseguito.
-- Le esecuzioni non sono elementi: vanno nelle tabelle generiche dei test (0120) con origine
-- «native» (ondate successive). La copertura è la relazione «verifies» (caso → story, epic, bug,
-- requisito…), creata dalla preparazione del modulo.

create table test_folders (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  space_id uuid not null,
  parent_id uuid,
  name text not null check (length(name) between 1 and 200),
  position integer not null default 0,
  source_key text not null default '' check (length(source_key) <= 300),   -- import da ALM
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, space_id) references spaces (tenant_id, id) on delete cascade,
  foreign key (tenant_id, parent_id) references test_folders (tenant_id, id) on delete cascade
);
create unique index test_folders_name_uq on test_folders
  (tenant_id, space_id, coalesce(parent_id, '00000000-0000-0000-0000-000000000000'::uuid), lower(name));
create index on test_folders (tenant_id, parent_id);
create unique index test_folders_source_uq on test_folders (tenant_id, source_key) where source_key <> '';
select enable_tenant_rls('test_folders');

create table ext_test_case (
  tenant_id uuid not null,
  element_id uuid not null,
  folder_id uuid,
  application_id uuid,
  kind text not null default 'manual' check (kind in ('manual', 'automated')),
  -- identificativo del test automatico (per JUnit «classname.name»): unico per applicazione
  automation_key text not null default '' check (length(automation_key) <= 500),
  preconditions text not null default '' check (length(preconditions) <= 20000),
  steps jsonb not null default '[]' check (jsonb_typeof(steps) = 'array'),   -- [{action, expected, data}]
  steps_version integer not null default 1 check (steps_version >= 1),
  source_key text not null default '' check (length(source_key) <= 300),     -- import da ALM
  primary key (tenant_id, element_id),
  foreign key (tenant_id, element_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, folder_id) references test_folders (tenant_id, id) on delete set null (folder_id),
  foreign key (tenant_id, application_id) references elements (tenant_id, id) on delete set null (application_id)
);
create index on ext_test_case (tenant_id, folder_id);
create index on ext_test_case (tenant_id, application_id);
create unique index ext_test_case_automation_uq on ext_test_case
  (tenant_id, coalesce(application_id, '00000000-0000-0000-0000-000000000000'::uuid), automation_key) where automation_key <> '';
create unique index ext_test_case_source_uq on ext_test_case (tenant_id, source_key) where source_key <> '';
select enable_tenant_rls('ext_test_case');

create table test_case_versions (
  tenant_id uuid not null references tenants(id) on delete cascade,
  case_id uuid not null,
  version integer not null check (version >= 1),
  preconditions text not null default '',
  steps jsonb not null,
  created_by uuid,
  created_at timestamptz not null default now(),
  primary key (tenant_id, case_id, version),
  foreign key (tenant_id, case_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by)
);
create index on test_case_versions (tenant_id, created_by);
select enable_tenant_rls('test_case_versions');
