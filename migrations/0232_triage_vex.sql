-- Triage delle vulnerabilità (DevSecOps, passo 2): «ci riguarda?» prima di correggere.
--
-- Una dichiarazione (nel linguaggio VEX) vale per una CVE, su un pacchetto o su tutti, su
-- un'applicazione o su tutte: chi fa sicurezza la scrive una volta e vale per ogni applicazione
-- che usa quella libreria, oggi e domani (anche per i finding che arriveranno). Ha sempre una
-- scadenza: scaduta o revocata, le vulnerabilità tornano da correggere da sole.
--
-- «not_affected» porta i finding allo stadio omonimo (fuori dal lavoro da fare, con il motivo
-- standard VEX); «affected» conferma che la CVE ci riguarda: non cambia lo stadio, dice che il
-- triage è fatto.
--
-- Dai report degli scanner arrivano anche due segnali: la CVE è nel catalogo KEV (sfruttata
-- davvero) e la probabilità EPSS di sfruttamento nei prossimi 30 giorni.

create table vuln_statements (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  number integer not null,
  cve text not null check (length(cve) between 3 and 100),
  -- null: qualsiasi pacchetto; altrimenti il nome come arriva dagli scanner (confronto senza maiuscole)
  package text check (package is null or length(package) between 1 and 300),
  -- null: tutte le applicazioni
  application_id uuid,
  status text not null check (status in ('not_affected','affected')),
  justification text check (justification in ('component_not_present','vulnerable_code_not_present',
    'vulnerable_code_not_in_execute_path','vulnerable_code_cannot_be_controlled_by_adversary','inline_mitigations_already_exist')),
  note text not null check (length(btrim(note)) between 1 and 4000),
  until date not null,
  created_by uuid,
  created_at timestamptz not null default now(),
  revoked_at timestamptz,
  revoked_by uuid,
  revoke_note text not null default '' check (length(revoke_note) <= 2000),
  primary key (tenant_id, id),
  foreign key (tenant_id, application_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by),
  foreign key (tenant_id, revoked_by) references members (tenant_id, id) on delete set null (revoked_by),
  constraint vuln_statements_justified check (status <> 'not_affected' or justification is not null)
);
create unique index vuln_statements_number_uq on vuln_statements (tenant_id, number);
-- Una sola dichiarazione in vigore per CVE, pacchetto e applicazione.
create unique index vuln_statements_open_uq on vuln_statements
  (tenant_id, cve, lower(coalesce(package, '')), coalesce(application_id, '00000000-0000-0000-0000-000000000000'::uuid))
  where revoked_at is null;
create index on vuln_statements (tenant_id, cve);
create index on vuln_statements (tenant_id, application_id);
select enable_tenant_rls('vuln_statements');

alter table findings drop constraint findings_stage_check;
alter table findings add constraint findings_stage_check
  check (stage in ('open','taken','in_progress','exception','resolved','closed','false_positive','not_affected'));
alter table findings drop constraint findings_closed_reason_check;
alter table findings add constraint findings_closed_reason_check
  check (closed_reason in ('auto','manual','false_positive','not_affected'));
alter table findings
  add column statement_id uuid,
  add column kev boolean not null default false,
  add column epss real check (epss is null or (epss >= 0 and epss <= 1));
alter table findings
  add constraint findings_statement_fk foreign key (tenant_id, statement_id) references vuln_statements (tenant_id, id) on delete set null (statement_id);
create index on findings (tenant_id, statement_id) where statement_id is not null;
create index findings_cve_stage_idx on findings (tenant_id, cve, stage);

-- La dichiarazione in vigore che vale per un finding: la più specifica (applicazione, poi
-- pacchetto), a parità la più recente. La CVE si confronta anche con gli alias (GHSA…).
create or replace function vuln_best_statement(p_cve text, p_aliases text[], p_package text, p_app uuid, p_today date)
returns table (id uuid, status text, number integer, justification text, created_by uuid)
language sql stable as $$
  select st.id, st.status, st.number, st.justification, st.created_by
  from vuln_statements st
  where st.revoked_at is null and st.until >= p_today
    and (st.cve = p_cve or st.cve = any(coalesce(p_aliases, '{}')))
    and (st.package is null or lower(st.package) = lower(coalesce(p_package, '')))
    and (st.application_id is null or st.application_id = p_app)
  order by (st.application_id is not null) desc, (st.package is not null) desc, st.created_at desc, st.number desc
  limit 1
$$;
