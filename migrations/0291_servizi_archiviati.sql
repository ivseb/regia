-- Servizi archiviati.
--
-- Un servizio nasce quando una pipeline invia dati con quel nome e non si poteva più togliere: restava negli
-- elenchi (matrice degli ambienti, azioni consentite, aderenza...) anche se non esiste più. Ora si archivia:
-- sparisce dagli elenchi e dai contatori correnti, lo storico (rilasci, deploy, DORA, audit) resta. Se la
-- pipeline continua a inviare dati il servizio li accetta e resta archiviato (last_seen_at si aggiorna, così
-- si vede che è ancora attivo); si ripristina solo a mano.
alter table services add column archived_at timestamptz;
alter table services add column archived_note text;
create index services_attivi_idx on services (tenant_id, application_element_id) where archived_at is null;
