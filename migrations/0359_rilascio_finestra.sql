-- Finestra di un rilascio pianificato (verifica di usabilità, L26): data e ora di inizio e di fine.
-- Quando il rilascio ha un change con la finestra compilata vale quella del change; queste colonne
-- servono ai rilasci senza change, o con un change che non ha ancora la finestra.
alter table release_plans add column window_start timestamptz;
alter table release_plans add column window_end timestamptz;
alter table release_plans add constraint release_plans_window_ck
  check ((window_start is null) = (window_end is null) and (window_start is null or window_end > window_start));
