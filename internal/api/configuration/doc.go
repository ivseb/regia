// Package configuration serve la configurazione dell'organizzazione e la sua tracciabilità: responsabili della
// configurazione (/api/v1/config-owners), impostazioni sensibili e doppia firma (/api/v1/config-
// sensitive), registro delle modifiche (/api/v1/config-audit, /api/v1/audit) e impostazioni di
// progetto e contenuti. Richiede una sessione con organizzazione attiva; chi può cambiare che cosa
// dipende dal responsabile di quell'area o da tenant.admin, e il registro si legge con il permesso di
// lettura dell'audit.
package configuration
