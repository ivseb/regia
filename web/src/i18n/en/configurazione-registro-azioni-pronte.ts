import type { Translation } from "../types";
import type it from "../it/configurazione-registro-azioni-pronte";

export default {
  "configurazione.audit.action.azione_pronta.domanda": "Question added or removed in a questionnaire",
  "configurazione.audit.action.azione_pronta.campo": "Field made required for a phase",
  "configurazione.audit.action.azione_pronta.sla": "Due days of a severity changed",
  "configurazione.audit.action.azione_pronta.norma": "Requirement extended to an application",
  "configurazione.audit.action.azione_pronta.indietro": "Step to go back added",
} satisfies Translation<typeof it>;
