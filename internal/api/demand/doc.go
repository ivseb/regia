// Package demand serve le richieste di demand: /api/v1/demand/requests e /api/v1/demand/campaigns, i dati della
// domanda sugli elementi (/api/v1/elements/{ref}/…: riepilogo, stime attese, controllo del budget), le
// persone coinvolte (/api/v1/involve) e il confronto storico dell'AI. Richiede una sessione con
// organizzazione attiva; una rotta di impostazioni chiede il permesso di amministrare i processi.
// Regole e query sono in internal/modules/demand.
package demand
