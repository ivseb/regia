-- Ritiro, scadenza e sollecito delle approvazioni (verifica di usabilità, B1 e G8).
--
-- Ritiro: chi ha chiesto un'approvazione per errore la ritira con una motivazione. La richiesta si
-- chiude come «cancelled» (stato già previsto da approval_requests). Un trasferimento di budget o tra
-- stanziamenti ritirato non è respinto: ha uno stato suo, «cancelled», che non conta nei totali.
--
-- Scadenza e sollecito: l'iter di «Chi approva» può dare alla decisione una scadenza in giorni
-- lavorativi (approval_policies.rules->'due_days'). La richiesta la ricorda in due_at; chi l'ha chiesta
-- (o il demand manager, o il PMO) sollecita chi deve decidere (reminded_at, al massimo una volta al
-- giorno); il job del server, alla scadenza, manda l'escalation una volta sola (escalated_at).

alter table budget_transfers drop constraint if exists budget_transfers_status_check;
alter table budget_transfers add constraint budget_transfers_status_check
  check (status in ('pending', 'approved', 'rejected', 'cancelled'));

alter table allocation_transfers drop constraint if exists allocation_transfers_status_check;
alter table allocation_transfers add constraint allocation_transfers_status_check
  check (status in ('pending', 'approved', 'rejected', 'cancelled'));

alter table approval_requests
  add column due_at timestamptz,
  add column reminded_at timestamptz,
  add column escalated_at timestamptz;

create index approval_requests_due_idx on approval_requests (tenant_id, due_at)
  where status = 'pending' and due_at is not null and escalated_at is null;
