// Package audit contiene il gestore dell'esportazione del registro di audit in CSV (GET /api/v1/audit/export), con
// gli stessi filtri della pagina del registro. La rotta è registrata da internal/api/admin dietro il
// permesso di lettura dell'audit; qui si leggono i filtri e si scrive il file, mentre la catena di
// controllo è in internal/platform/audit.
package audit
