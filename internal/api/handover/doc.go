// Package handover serve il passaggio di consegne quando una persona esce o viene sospesa
// (/api/v1/admin/members/{id}/handover): elenca ciò che resterebbe senza responsabile e lo passa a
// un'altra persona. Richiede un amministratore con sessione (shared.AdminSession) e il permesso
// member.handover; l'elenco e il passaggio sono in internal/modules/handover.
package handover
