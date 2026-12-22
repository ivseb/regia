// Package privacy serve l'area del DPO sotto /api/v1/privacy: registro dei trattamenti, DPIA, violazioni di dati
// personali con la scadenza delle 72 ore e flussi tra applicazioni. Richiede una sessione con
// organizzazione attiva; le regole stanno in internal/modules/privacy (le violazioni sono incidenti di
// internal/modules/risk).
package privacy
