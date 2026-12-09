-- Ondata 4, test e accettazione (docs/test-management.md): il ciclo di test ha un tipo, un
-- progetto e dei criteri di uscita, e il ciclo di accettazione si fa firmare dal business.
--
-- Tipo e criteri valgono per i cicli nativi: i cicli importati o letti da ALM e quelli di prima
-- restano «senza tipo» (colonna nulla). L'elenco dei tipi è fisso nel codice, le etichette si
-- traducono e non si configurano.

alter table test_sets add column cycle_kind text;
alter table test_sets add constraint test_sets_cycle_kind_check
  check (cycle_kind is null or cycle_kind in ('sistema', 'integrazione', 'accettazione', 'regressione', 'prestazioni', 'sicurezza'));

-- Il progetto a cui il ciclo appartiene, oltre all'applicazione e alla versione.
alter table test_sets add column project_element_id uuid;
alter table test_sets add constraint test_sets_project_fk
  foreign key (tenant_id, project_element_id) references elements (tenant_id, id) on delete set null (project_element_id);
create index test_sets_project_idx on test_sets (tenant_id, project_element_id) where project_element_id is not null;
create index test_sets_kind_idx on test_sets (tenant_id, cycle_kind) where cycle_kind is not null;

-- Criteri di uscita: {min_executed_pct, max_failed, max_blocked, max_open_defects: {critical, high, medium},
-- requirements_covered}. Nulli = si usano i valori predefiniti del tipo (testing_settings.exit_defaults).
alter table test_sets add column exit_criteria jsonb;
alter table test_sets add constraint test_sets_exit_criteria_check
  check (exit_criteria is null or jsonb_typeof(exit_criteria) = 'object');

alter table testing_settings add column exit_defaults jsonb not null default '{}'::jsonb;
alter table testing_settings add constraint testing_settings_exit_defaults_check
  check (jsonb_typeof(exit_defaults) = 'object');
