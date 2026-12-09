-- Deroghe ed eccezioni uniformi (C12): classi di deroga, rinnovi contati. Le due tabelle di prima restano
-- (ext_exception per i requisiti, vuln_exceptions per le vulnerabilita'): sopra c'e' un modello comune.

-- Classe di deroga: durata massima, rinnovi ammessi e preavviso per i casi che la condizione riconosce. La prima classe
-- (per ordinale) la cui condizione e' vera si assegna alla richiesta; senza classi valgono i massimi di sempre.
create table waiver_classes (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  key text not null,
  name text not null,
  applies_to text[] not null,
  condition text not null default '',
  max_days integer not null,
  max_renewals integer not null default 0,
  notice_days integer not null default 14,
  -- Solo descrittivo: chi decide lo dice «Chi approva» (con classe_deroga nella condizione di una regola).
  body_kind text,
  ratify_in_meeting boolean not null default false,
  -- La fonte della regola (una norma, una politica interna), come per le regole sulle vulnerabilita'.
  source text not null default '',
  ordinal integer not null default 0,
  archived boolean not null default false,
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  constraint waiver_classes_key_format check (key ~ '^[a-z][a-z0-9_]{0,39}$'),
  constraint waiver_classes_name_len check (length(name) between 1 and 120),
  constraint waiver_classes_applies_to_set check (cardinality(applies_to) > 0 and applies_to <@ array['requisito','vulnerabilita','piano_rimedio']::text[]),
  constraint waiver_classes_condition_len check (length(condition) <= 2000),
  constraint waiver_classes_max_days_range check (max_days between 1 and 1095),
  constraint waiver_classes_max_renewals_range check (max_renewals between 0 and 10),
  constraint waiver_classes_notice_range check (notice_days between 0 and 120),
  constraint waiver_classes_body_kind_format check (body_kind is null or body_kind ~ '^[a-z][a-z0-9_]{0,40}$'),
  constraint waiver_classes_source_len check (length(source) <= 500)
);
create unique index waiver_classes_key_uq on waiver_classes (tenant_id, key);
select enable_tenant_rls('waiver_classes');

-- Deroga al requisito: classe assegnata e catena dei rinnovi.
alter table ext_exception
  add column waiver_class_id uuid,
  add column renewal_of uuid,
  add column renewal_count integer not null default 0,
  add constraint ext_exception_renewal_count_ck check (renewal_count >= 0),
  add constraint ext_exception_class_fk foreign key (tenant_id, waiver_class_id) references waiver_classes (tenant_id, id) on delete set null (waiver_class_id),
  add constraint ext_exception_renewal_fk foreign key (tenant_id, renewal_of) references ext_exception (tenant_id, element_id) on delete set null (renewal_of);
create index on ext_exception (tenant_id, waiver_class_id);
create index on ext_exception (tenant_id, renewal_of);
alter table ext_exception drop constraint if exists ext_exception_stage_check;
alter table ext_exception add constraint ext_exception_stage_check
  check (stage in ('draft','pending','approved','rejected','expired','revoked','renewed'));

-- Eccezione sulla vulnerabilita': lo stesso, con lo stato «rinnovata».
alter table vuln_exceptions
  add column waiver_class_id uuid,
  add column renewal_of uuid,
  add column renewal_count integer not null default 0,
  add constraint vuln_exceptions_renewal_count_ck check (renewal_count >= 0),
  add constraint vuln_exceptions_class_fk foreign key (tenant_id, waiver_class_id) references waiver_classes (tenant_id, id) on delete set null (waiver_class_id),
  add constraint vuln_exceptions_renewal_fk foreign key (tenant_id, renewal_of) references vuln_exceptions (tenant_id, id) on delete set null (renewal_of);
create index on vuln_exceptions (tenant_id, waiver_class_id);
create index on vuln_exceptions (tenant_id, renewal_of);
alter table vuln_exceptions drop constraint if exists vuln_exceptions_status_check;
alter table vuln_exceptions add constraint vuln_exceptions_status_check
  check (status in ('pending','approved','rejected','expired','revoked','renewed'));
