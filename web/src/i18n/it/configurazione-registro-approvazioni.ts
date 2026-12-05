// Registro di audit: etichette delle azioni, Approvazioni. Una frase breve al participio, per chi non è tecnico.
// Chi aggiunge un'azione nuova scrive qui (o in un altro configurazione-registro-*.ts) le etichette it ed en:
// il test internal/platform/audit/etichette_test.go fallisce se ne manca una.
import type { Source } from "../types";

export default {
  "configurazione.audit.action.approval.open": "Approvazione aperta",
  "configurazione.audit.action.approval.policy.update": "Politica di approvazione modificata",
  "configurazione.audit.action.approval.together": "Richiesta approvata insieme al budget",
  "configurazione.audit.action.risk.norme.update": "Norme dell'organizzazione modificate",
  "configurazione.audit.action.budget.approved_amount": "Importo approvato indicato prima della decisione",
  "configurazione.audit.action.budget.reduce": "Budget ridotto all'importo approvato",
} satisfies Source;
