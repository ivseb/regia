// Etichette del registro per il ritiro e il sollecito delle approvazioni e il controllo del budget
// (verifica di usabilità, prima ondata: B1, G8, N2).
import type { Source } from "../types";

export default {
  "configurazione.audit.action.approval.withdraw": "Richiesta di approvazione ritirata",
  "configurazione.audit.action.approval.remind": "Decisione sollecitata",
  "configurazione.audit.action.budget.withdrawn": "Budget ritirato dall'approvazione",
  "configurazione.audit.action.budget.transfer.cancelled": "Trasferimento di budget ritirato",
  "configurazione.audit.action.process.budget_check": "Controllo del budget cambiato nel processo",
  "configurazione.audit.action.demand.estimate_over_approved": "Stima oltre l'importo approvato",
} satisfies Source;
