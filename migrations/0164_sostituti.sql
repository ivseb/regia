-- Sostituti per assenza (docs/sviluppo/sostituti.md): la tabella delegations esiste dalla 0001 e
-- il motore la legge già (approvazioni, notifiche, timesheet), ma nessuna pagina la scriveva.
-- Da qui la scrivono il Profilo («Quando sei assente») e la scheda della persona per chi amministra.

-- Chi ha nominato il sostituto (la persona stessa o chi amministra), quando, e una nota facoltativa
-- («ferie», «congresso a Berlino»). Le righe scritte prima restano senza autore.
alter table delegations add column created_by uuid;
alter table delegations add column created_at timestamptz not null default now();
alter table delegations add column note text check (note is null or length(note) <= 500);
alter table delegations add constraint delegations_created_by_fk
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by);

-- La RLS del tenant c'è già (ciclo finale della 0001 su ogni tabella con tenant_id): la si attiva
-- qui solo se mancasse, così la migrazione non dipende da come è nato il database.
do $$
begin
  if not exists (select 1 from pg_class where oid = 'delegations'::regclass and relrowsecurity) then
    perform enable_tenant_rls('delegations');
  end if;
end $$;

-- Ricerche per periodo: le sostituzioni di chi si assenta e di chi sostituisce che finiscono
-- dopo un certo momento (in corso o future), per i controlli di sovrapposizione e di catena e
-- per gli elenchi. Quella su from_member_id e valid_from della 0001 resta per il motore.
create index delegations_to_period_idx on delegations (tenant_id, to_member_id, valid_to, valid_from);
create index delegations_from_period_idx on delegations (tenant_id, from_member_id, valid_to);
