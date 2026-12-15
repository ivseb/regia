-- Un rifiuto di fatturazione riguarda il fornitore configurato per l'organizzazione.
-- Il periodo di sospensione è condiviso fra le repliche. Nessun tentativo automatico.
alter table ai_providers add column billing_error_at timestamptz;
