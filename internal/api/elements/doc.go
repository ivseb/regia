// Package elements serve gli elementi generici del nucleo: lettura, creazione, modifica e transizioni
// (/api/v1/elements), tipi (/api/v1/types), campi (/api/v1/fields), ricerca con il linguaggio di query
// (GET /api/v1/elements, /api/v1/query/suggest e /fields) e nomi degli stati. Richiede una sessione
// con organizzazione attiva; visibilità e permessi di ogni elemento li decide internal/engine, e la
// configurazione di tipi e campi richiede permessi amministrativi.
package elements
