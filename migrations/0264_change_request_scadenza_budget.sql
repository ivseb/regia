-- La change request può chiedere una nuova scadenza del progetto e dichiarare un nuovo budget
-- (Voltaria, G14). La scadenza all'approvazione diventa quella del progetto, prima della nuova
-- baseline; il budget resta solo dichiarato: cambia con una revisione in Finanza. Si conservano
-- anche i valori in vigore alla nascita, per leggere «dal … al …» e «da … a …».
alter table ext_change_request
  add column proposed_end date,
  add column current_target date,
  add column proposed_budget_cents bigint check (proposed_budget_cents is null or proposed_budget_cents >= 0),
  add column current_budget_cents bigint;
