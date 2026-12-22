// Package ai serve le rotte /api/v1/ai: stato dell'assistente, impostazioni, fornitori e modelli, consumi,
// conversazioni, bozze e riassunti a partire da testi e allegati (OCR compreso). Impostazioni,
// fornitori e consumi sono riservati a chi amministra (shared.AdminOnly per leggere,
// shared.AdminSession per modificare); le conversazioni e le funzioni di scrittura sono per gli utenti
// dell'organizzazione e rispettano portal.submit, element.write o projects.plan secondo la funzione.
// Il servizio è internal/ai; qui si decodifica e si traduce l'errore.
package ai
