-- Approvare un importo diverso (simulazione Voltaria, G9): chi chiude la catena può approvare meno di quanto presentato.
--   presented_cents: il totale presentato, scritto solo se l'approvazione lo ha ridotto (le righe dopo la riduzione hanno l'importo approvato);
--   approved_target_cents: l'importo che chi decide l'ultimo passo ha indicato prima della decisione; si applica alla chiusura con approvazione.
alter table budgets add column presented_cents bigint check (presented_cents >= 0);
alter table budgets add column approved_target_cents bigint check (approved_target_cents >= 0);
