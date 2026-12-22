// Package finance serve il denaro dell'organizzazione: periodi e stanziamenti del budget (/api/v1/budget), budget e
// importazioni (/api/v1/finance), tariffe, ore registrate e albero delle unità con i loro importi
// (/api/v1/org/units). Richiede una sessione con organizzazione attiva; le letture dei dati finanziari
// richiedono il permesso di lettura della finanza. Regole e query sono in internal/modules/finance.
package finance
