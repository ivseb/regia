-- Descrizione breve della vulnerabilità, se lo scanner la riporta (il titolo o il riassunto
-- dell'avviso): serve al triage per capire di cosa si tratta senza uscire da Regia. Facoltativa.
alter table findings add column summary text;
