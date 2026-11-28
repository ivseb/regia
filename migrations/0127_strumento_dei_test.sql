-- Gestione dei test, ondata 3: strumento dei test per organizzazione e per applicazione, test
-- automatici da JUnit (docs/sviluppo/test-management.md).
--
-- Lo strumento dei test dice quali origini delle tabelle generiche contano per certificazione
-- del rilascio, gate ed evidenze:
--   alm     solo i test set letti da ALM (origin «alm»): ALM resta lo strumento dei test;
--   native  solo la gestione dei test di Regia (origin «native» e lo storico «import»);
--   both    tutto (predefinito: chi ha solo una delle due fonti non deve scegliere).
-- Un'applicazione può scegliere diversamente dall'organizzazione (per esempio durante la
-- migrazione da ALM, progetto per progetto). I test set senza applicazione seguono
-- l'organizzazione.

create table testing_settings (
  tenant_id uuid primary key references tenants(id) on delete cascade,
  source text not null default 'both' check (source in ('alm', 'native', 'both')),
  -- Spazio in cui nascono i casi automatici di JUnit quando la richiesta non ne indica uno.
  junit_space_id uuid,
  updated_by uuid,
  updated_at timestamptz not null default now(),
  foreign key (tenant_id, junit_space_id) references spaces (tenant_id, id) on delete set null (junit_space_id),
  foreign key (tenant_id, updated_by) references members (tenant_id, id) on delete set null (updated_by)
);
create index on testing_settings (tenant_id, junit_space_id);
create index on testing_settings (tenant_id, updated_by);
select enable_tenant_rls('testing_settings');

create table testing_app_source (
  tenant_id uuid not null references tenants(id) on delete cascade,
  application_id uuid not null,
  source text not null check (source in ('alm', 'native', 'both')),
  updated_by uuid,
  updated_at timestamptz not null default now(),
  primary key (tenant_id, application_id),
  foreign key (tenant_id, application_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, updated_by) references members (tenant_id, id) on delete set null (updated_by)
);
create index on testing_app_source (tenant_id, updated_by);
select enable_tenant_rls('testing_app_source');

-- L'origine conta per l'applicazione? (Senza righe: tutto conta.)
create or replace function test_origin_counts(p_origin text, p_app uuid) returns boolean language sql stable as $$
  select case coalesce((select source from testing_app_source where application_id = p_app),
                       (select source from testing_settings limit 1), 'both')
    when 'alm' then p_origin = 'alm'
    when 'native' then p_origin in ('native', 'import')
    else true end
$$;

-- Un difetto conta se conta l'origine per almeno uno dei suoi test set (o per l'organizzazione,
-- se non ne ha).
create or replace function test_defect_counts(p_origin text, p_sets uuid[]) returns boolean language sql stable as $$
  select case when cardinality(p_sets) = 0 then test_origin_counts(p_origin, null)
    else exists (select 1 from test_sets s where s.id = any(p_sets) and test_origin_counts(p_origin, s.application_element_id)) end
$$;

-- Test automatici: il ciclo nato da JUnit ha una chiave stabile (applicazione, versione, ambiente,
-- change, nome) e le esecuzioni una chiave per file e test, così rimandare lo stesso file non
-- duplica nulla.
alter table test_sets add column automated boolean not null default false;
