-- Il test di sicurezza pianificato (pentest, DAST, revisione del codice, audit) e il metodo di verifica dei requisiti.
--
-- 1. Il test è un elemento (tipo «security_test», prefisso PT) con la sua estensione: cosa si prova (applicazioni e
--    versioni, perimetro), chi lo fa, la finestra, l'esito e il rapporto. Il codice del fornitore (external_ref) è unico
--    nell'organizzazione se presente. Le finestre si validano solo «dal non dopo al»: servono anche per la storia.
create table ext_security_test (
  tenant_id uuid not null,
  element_id uuid not null,
  kind text not null constraint ext_security_test_kind_check
    check (kind in ('pentest','dast','revisione_codice','audit')),
  stage text not null default 'requested' constraint ext_security_test_stage_check
    check (stage in ('requested','preparing','planned','running','concluded','cancelled')),
  project_element_id uuid,
  application_ids uuid[] not null constraint ext_security_test_applications_check check (cardinality(application_ids) > 0),
  versions jsonb not null default '{}' constraint ext_security_test_versions_check check (jsonb_typeof(versions) = 'object'),
  scope text not null default '' constraint ext_security_test_scope_check check (length(scope) <= 10000),
  cost_band text not null default '' constraint ext_security_test_cost_band_check check (length(cost_band) <= 200),
  provider text not null default '' constraint ext_security_test_provider_check check (length(provider) <= 200),
  external_ref text constraint ext_security_test_external_ref_check check (external_ref is null or length(external_ref) between 1 and 60),
  window_from date,
  window_to date,
  outcome text constraint ext_security_test_outcome_check
    check (outcome is null or outcome in ('superato','superato_con_rilievi','non_superato')),
  concluded_at timestamptz,
  report_url text constraint ext_security_test_report_url_check check (report_url is null or length(report_url) <= 2000),
  created_by uuid,
  created_at timestamptz not null default now(),
  primary key (tenant_id, element_id),
  constraint ext_security_test_window_check check (window_from is null or window_to is null or window_from <= window_to),
  constraint ext_security_test_concluded_check check (stage <> 'concluded' or (outcome is not null and concluded_at is not null)),
  foreign key (tenant_id, element_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, project_element_id) references elements (tenant_id, id) on delete set null (project_element_id),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by)
);
create index on ext_security_test (tenant_id, project_element_id);
create index on ext_security_test (tenant_id, created_by);
create index on ext_security_test (tenant_id, kind, stage);
create index ext_security_test_apps_idx on ext_security_test using gin (application_ids);
create unique index ext_security_test_external_ref_idx on ext_security_test (tenant_id, lower(external_ref)) where external_ref is not null;
select enable_tenant_rls('ext_security_test');

-- 2. Il metodo di verifica di un requisito può essere anche «pentest» o «audit»: l'esito di un test concluso li chiude
--    in blocco. I requisiti esistenti non cambiano.
alter table ext_requirement drop constraint if exists ext_requirement_verification_method_check;
alter table ext_requirement add constraint ext_requirement_verification_method_check
  check (verification_method in ('manual','evidence','pentest','audit'));
