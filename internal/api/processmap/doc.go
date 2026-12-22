// Package processmap serve la mappa d'insieme dei processi (GET /api/v1/process-map), in sola lettura: versioni
// pubblicate, tipi di valutazione e politiche di approvazione. Richiede una sessione ed è negata al
// richiedente del portale (shared.InternalOnly). I dati li legge internal/modules/processmap.
package processmap
