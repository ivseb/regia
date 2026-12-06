-- L'effetto di un aggiornamento proposto sulle vulnerabilità: la pipeline del repository
-- infrastrutturale analizza l'immagine che gira e quella proposta e manda il confronto (chiuse,
-- nuove, rimaste per gravità, con il riferimento analizzato e l'ora). Null = non analizzato.

alter table dependency_updates add column impact jsonb;
