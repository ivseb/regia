// Package architecture serve il catalogo di architettura: /api/v1/architecture/applications e /assets, i team
// (/api/v1/teams, anche archiviati), le etichette di criticità e gli impatti tecnici di una richiesta.
// Richiede una sessione con organizzazione attiva; le scritture sul catalogo chiedono
// architecture.write (o tenant.admin) e sono verificate da internal/modules/architecture.
package architecture
