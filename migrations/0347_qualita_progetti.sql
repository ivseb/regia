-- Ondata 5 (C15): semaforo di qualità dei progetti. Rosso se le applicazioni dei work package hanno
-- vulnerabilità critiche aperte, o se i difetti bloccanti aperti superano questa soglia; giallo se ci sono
-- vulnerabilità alte aperte. La soglia è del tenant, accanto alle tolleranze su tempi e budget.
alter table project_settings add column quality_blockers_max integer not null default 0 check (quality_blockers_max between 0 and 1000);
