-- Ripetizione periodica dei test di sicurezza secondo la criticità dell'applicazione.
--
-- Un valore (in mesi) per tipo di test e criticità di sistema; 0 = non si ripete. Come la tabella dei tempi delle
-- vulnerabilità, ha anche il caso «uguale per tutte» nell'interfaccia.
create table sectest_cadence (
  tenant_id uuid not null references tenants (id) on delete cascade,
  kind text not null constraint sectest_cadence_kind_check check (kind in ('pentest','dast','revisione_codice','audit')),
  criticality text not null constraint sectest_cadence_criticality_check check (criticality in ('low','medium','high','critical')),
  months integer not null constraint sectest_cadence_months_check check (months between 0 and 120),
  primary key (tenant_id, kind, criticality)
);
select enable_tenant_rls('sectest_cadence');

-- L'avviso di una scadenza parte una volta sola per applicazione, tipo e data.
create table sectest_notices (
  tenant_id uuid not null,
  application_element_id uuid not null,
  kind text not null constraint sectest_notices_kind_check check (kind in ('pentest','dast','revisione_codice','audit')),
  due_on date not null,
  sent_at timestamptz not null default now(),
  primary key (tenant_id, application_element_id, kind, due_on),
  foreign key (tenant_id, application_element_id) references elements (tenant_id, id) on delete cascade
);
select enable_tenant_rls('sectest_notices');
