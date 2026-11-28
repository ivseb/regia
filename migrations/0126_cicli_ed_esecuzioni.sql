-- Gestione dei test, ondata 2: cicli, esecuzione passo per passo e bug dai passi
-- (docs/sviluppo/test-management.md).
--
-- Un ciclo è un test set di origine «native» (tabelle generiche della 0120): ha applicazione,
-- versione (colonna release), ambiente e numero di change come i test set letti da ALM, quindi
-- certificazione del rilascio e gate lo contano senza cambiare. I casi pianificati sono righe
-- di test_set_items legate al caso; un'esecuzione è una riga di test_runs con i suoi passi in
-- test_run_steps. Un bug aperto da un passo è un elemento del motore e una riga di
-- test_defects (origin «native», element_id): un trigger tiene allineati fase, titolo e gravità.

-- Ciclo: dati propri della gestione nativa.
alter table test_sets add column environment text not null default '' check (length(environment) <= 120);
alter table test_sets add column description text not null default '' check (length(description) <= 20000);
alter table test_sets add column starts_on date;
alter table test_sets add column ends_on date;
alter table test_sets add column created_by uuid;
alter table test_sets add constraint test_sets_created_by_fk foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by);
create index on test_sets (tenant_id, created_by);
create index test_sets_native_idx on test_sets (tenant_id, origin, status) where origin <> 'alm';

-- Caso pianificato: il caso, chi lo esegue, la posizione nel ciclo.
alter table test_set_items add column test_case_id uuid;
alter table test_set_items add column assignee_id uuid;
alter table test_set_items add column position integer not null default 0;
alter table test_set_items add constraint test_set_items_case_fk foreign key (tenant_id, test_case_id) references elements (tenant_id, id) on delete set null (test_case_id);
alter table test_set_items add constraint test_set_items_assignee_fk foreign key (tenant_id, assignee_id) references members (tenant_id, id) on delete set null (assignee_id);
create unique index test_set_items_case_uq on test_set_items (tenant_id, test_set_id, test_case_id) where test_case_id is not null;
create index on test_set_items (tenant_id, test_case_id);
create index on test_set_items (tenant_id, assignee_id);

-- Esecuzione: il caso e la sua versione, chi l'ha eseguita, quando è finita, le note.
-- Un'esecuzione in corso ha completed_at nullo (e status «not_completed»).
alter table test_runs add column test_case_id uuid;
alter table test_runs add column case_version integer;
alter table test_runs add column tester_member_id uuid;
alter table test_runs add column started_at timestamptz;
alter table test_runs add column completed_at timestamptz;
alter table test_runs add column notes text not null default '' check (length(notes) <= 20000);
alter table test_runs add constraint test_runs_case_fk foreign key (tenant_id, test_case_id) references elements (tenant_id, id) on delete set null (test_case_id);
alter table test_runs add constraint test_runs_tester_fk foreign key (tenant_id, tester_member_id) references members (tenant_id, id) on delete set null (tester_member_id);
create index test_runs_case_idx on test_runs (tenant_id, test_case_id, executed_at desc) where test_case_id is not null;
create index on test_runs (tenant_id, tester_member_id);

-- Passi eseguiti: copia dei passi del caso alla partenza, con esito e risultato effettivo.
create table test_run_steps (
  tenant_id uuid not null references tenants(id) on delete cascade,
  run_id uuid not null,
  position integer not null check (position >= 1),
  action text not null default '',
  expected text not null default '',
  data text not null default '',
  status text not null default 'no_run' check (status in ('passed', 'failed', 'blocked', 'na', 'no_run')),
  actual text not null default '' check (length(actual) <= 20000),
  bug_id uuid,
  executed_at timestamptz,
  primary key (tenant_id, run_id, position),
  foreign key (tenant_id, run_id) references test_runs (tenant_id, id) on delete cascade,
  foreign key (tenant_id, bug_id) references elements (tenant_id, id) on delete set null (bug_id)
);
create index on test_run_steps (tenant_id, bug_id);
select enable_tenant_rls('test_run_steps');

-- Difetto nativo: il bug del motore.
alter table test_defects add column element_id uuid;
alter table test_defects add constraint test_defects_element_fk foreign key (tenant_id, element_id) references elements (tenant_id, id) on delete cascade;
create unique index test_defects_element_uq on test_defects (tenant_id, element_id) where element_id is not null;

-- Gravità del difetto dalla priorità del bug (nomi di partenza in italiano e in inglese).
create or replace function test_defect_severity(prio text) returns text language sql immutable as $$
  select case lower(coalesce(prio, ''))
    when 'bloccante' then 'critical' when 'blocker' then 'critical' when 'critica' then 'critical' when 'critical' then 'critical'
    when 'alta' then 'high' when 'high' then 'high'
    when 'normale' then 'medium' when 'media' then 'medium' when 'normal' then 'medium' when 'medium' then 'medium'
    when 'bassa' then 'low' when 'low' then 'low'
    else '' end
$$;

-- Il difetto segue il suo bug: fase (aperto se non è in una fase finale), titolo e priorità.
create or replace function test_defects_follow_element() returns trigger language plpgsql as $$
declare
  st_name text;
  st_cat text;
  prio text;
begin
  if new.state_id is not distinct from old.state_id and new.fields is not distinct from old.fields
     and new.deleted_at is not distinct from old.deleted_at and new.title is not distinct from old.title then
    return null;
  end if;
  if not exists (select 1 from test_defects where tenant_id = new.tenant_id and element_id = new.id) then
    return null;
  end if;
  select o.name, o.category into st_name, st_cat from options o where o.tenant_id = new.tenant_id and o.id = new.state_id;
  select o.name into prio from options o where o.tenant_id = new.tenant_id and o.id::text = new.fields->>'priorita';
  update test_defects set
    open = new.deleted_at is null and coalesce(st_cat, '') not in ('done', 'cancelled'),
    status = left(coalesce(st_name, ''), 60),
    summary = left(new.title, 300),
    severity = test_defect_severity(prio),
    raw_severity = left(coalesce(prio, ''), 60),
    source_updated_at = now(),
    updated_at = now()
  where tenant_id = new.tenant_id and element_id = new.id;
  return null;
end $$;

create trigger elements_test_defects after update on elements
  for each row execute function test_defects_follow_element();
