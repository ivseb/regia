-- Operazioni fuori produzione anche su Gitea Actions (workflow_dispatch, Gitea ≥ 1.23): il motore
-- «gitea» si aggiunge a quelli ammessi nel catalogo delle azioni consentite.
alter table ops_actions drop constraint ops_actions_engine_check;
alter table ops_actions add constraint ops_actions_engine_check check (engine in ('github','gitlab','gitea','simulated'));
