// Package docplan serve il piano documentale dei progetti: le regole che dicono quali documenti servono (/api/v1/plan-
// templates), i deliverable (/api/v1/deliverables), la configurazione (/api/v1/projects/document-plan)
// e il piano di un progetto (/api/v1/projects/{ref}/document-plan). Richiede una sessione con
// organizzazione attiva; le regole sono in internal/modules/docplan.
package docplan
