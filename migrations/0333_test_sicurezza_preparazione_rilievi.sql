-- La preparazione del test di sicurezza (checklist) e i rilievi collegati.
--
-- 1. Impostazioni per organizzazione: l'elenco di partenza della checklist per tipo di test e i giorni prima
--    dell'inizio della finestra entro cui ogni voce va chiusa, più il preavviso della ripetizione periodica.
create table sectest_settings (
  tenant_id uuid not null references tenants (id) on delete cascade,
  checklist_template jsonb not null default '{}' constraint sectest_settings_template_check check (jsonb_typeof(checklist_template) = 'object'),
  due_days_before integer not null default 5 constraint sectest_settings_due_days_check check (due_days_before between 0 and 120),
  notice_days integer not null default 30 constraint sectest_settings_notice_days_check check (notice_days between 0 and 365),
  updated_at timestamptz not null default now(),
  primary key (tenant_id)
);
select enable_tenant_rls('sectest_settings');

-- 2. Le voci della checklist di un test: nascono all'ingresso in «In preparazione».
create table security_test_checklist (
  tenant_id uuid not null,
  test_element_id uuid not null,
  ordinal integer not null,
  item text not null constraint security_test_checklist_item_check check (length(item) between 1 and 500),
  responsible_id uuid,
  due_on date,
  done boolean not null default false,
  done_by uuid,
  done_at timestamptz,
  note text not null default '' constraint security_test_checklist_note_check check (length(note) <= 2000),
  primary key (tenant_id, test_element_id, ordinal),
  constraint security_test_checklist_done_check check (done or (done_by is null and done_at is null)),
  foreign key (tenant_id, test_element_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, responsible_id) references members (tenant_id, id) on delete set null (responsible_id),
  foreign key (tenant_id, done_by) references members (tenant_id, id) on delete set null (done_by)
);
create index on security_test_checklist (tenant_id, responsible_id);
create index on security_test_checklist (tenant_id, done_by);
create index security_test_checklist_open_idx on security_test_checklist (tenant_id, due_on) where not done;
select enable_tenant_rls('security_test_checklist');

-- 3. I rilievi del test sono vulnerabilità come le altre; in più sanno da quale test vengono e quali requisiti smentiscono.
alter table findings
  add column security_test_element_id uuid,
  add column requirement_ids uuid[] not null default '{}';
alter table findings add constraint findings_security_test_fk
  foreign key (tenant_id, security_test_element_id) references elements (tenant_id, id) on delete set null (security_test_element_id);
create index findings_security_test_idx on findings (tenant_id, security_test_element_id) where security_test_element_id is not null;
