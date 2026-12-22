// Package risk serve rischi, fornitori ICT e incidenti: /api/v1/risks, /api/v1/incidents, /api/v1/regulatory-
// notifications, /api/v1/ict (fornitori, entità, contratti) e gli schemi di valutazione (/api/v1/risk-
// config). Richiede una sessione con organizzazione attiva; la lettura del tipo rischio e le
// approvazioni sono verificate da internal/modules/risk.
package risk
