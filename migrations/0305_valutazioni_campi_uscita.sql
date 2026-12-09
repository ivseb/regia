-- L'esito di una valutazione diventa un dato dell'elemento: il tipo di valutazione dice quali campi
-- della richiesta, del progetto o del work package scrivere alla conclusione (reviews/uscite.go,
-- docs/valutazioni.md). Ogni voce: {source, field, map}; source è outcome, score, percent oppure
-- answer:<chiave della domanda>; map traduce il valore di partenza nell'opzione del campo.
alter table review_types add column output_fields jsonb not null default '[]';
