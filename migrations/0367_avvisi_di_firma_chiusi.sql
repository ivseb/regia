-- Quando una richiesta di approvazione non è più in attesa (decisa, ritirata, annullata da un altro percorso), gli
-- avvisi che chiedevano la decisione («Aspetta la tua decisione…») non servono più a nessuno e diventano letti.
-- Lo fa il database perché le richieste si chiudono da molte strade (decisione, firma insieme, ritiro, annullamento
-- da un modulo): una per una se ne dimenticava qualcuna. Restano da leggere gli avvisi informativi
-- (ritirata, ratificata, non ratificata), che non chiedono niente.
create or replace function approval_close_notifications() returns trigger
language plpgsql as $$
begin
  if old.status = 'pending' and new.status <> 'pending' then
    update notifications set read_at = now()
    where tenant_id = new.tenant_id and kind = 'approval' and read_at is null
      and payload->>'request_id' = new.id::text
      and coalesce(payload->>'event', '') in ('', 'reminder', 'overdue', 'escalation');
  end if;
  return new;
end $$;

create trigger approval_requests_close_notifications after update of status on approval_requests
  for each row execute function approval_close_notifications();
