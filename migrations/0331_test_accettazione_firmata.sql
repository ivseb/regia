-- Accettazione firmata dal business: il ciclo di tipo «accettazione» apre una richiesta di
-- approvazione (soggetto test_acceptance) ancorata al progetto; chi firma è il referente di business
-- (o chi la politica @test_acceptance indica). La firma decade se dopo cambia un esito del ciclo.

alter table test_sets add column acceptance_status text not null default 'none';
alter table test_sets add constraint test_sets_acceptance_status_check
  check (acceptance_status in ('none', 'requested', 'signed', 'rejected'));
alter table test_sets add column acceptance_request_id uuid;
alter table test_sets add column acceptance_signed_by uuid;
alter table test_sets add column acceptance_signed_at timestamptz;
alter table test_sets add column acceptance_note text not null default '' check (length(acceptance_note) <= 4000);
alter table test_sets add constraint test_sets_acceptance_request_fk
  foreign key (tenant_id, acceptance_request_id) references approval_requests (tenant_id, id) on delete set null (acceptance_request_id);
alter table test_sets add constraint test_sets_acceptance_signed_by_fk
  foreign key (tenant_id, acceptance_signed_by) references members (tenant_id, id) on delete set null (acceptance_signed_by);
create index test_sets_acceptance_request_idx on test_sets (tenant_id, acceptance_request_id) where acceptance_request_id is not null;
create index test_sets_acceptance_signed_by_idx on test_sets (tenant_id, acceptance_signed_by) where acceptance_signed_by is not null;
create index test_sets_acceptance_idx on test_sets (tenant_id, acceptance_status) where acceptance_status <> 'none';

-- Il soggetto delle richieste di approvazione si estende leggendo il vincolo attuale, per non togliere i
-- soggetti aggiunti da altre migrazioni.
do $$
declare def text;
begin
  select pg_get_constraintdef(oid) into def from pg_constraint
  where conname = 'approval_requests_subject_check' and conrelid = 'approval_requests'::regclass;
  if def is not null and position('test_acceptance' in def) = 0 then
    execute 'alter table approval_requests drop constraint approval_requests_subject_check';
    execute 'alter table approval_requests add constraint approval_requests_subject_check ' ||
      replace(def, '])', ', ''test_acceptance''::text])');
  end if;
end $$;
