// Registro di audit: test di sicurezza pianificati e azioni in blocco sui requisiti.
import type { Source } from "../types";

export default {
  "configurazione.audit.action.sectest.setup": "Test di sicurezza preparati",
  "configurazione.audit.action.sectest.create": "Test di sicurezza richiesto",
  "configurazione.audit.action.sectest.update": "Test di sicurezza modificato",
  "configurazione.audit.action.sectest.checklist": "Lista di preparazione del test cambiata",
  "configurazione.audit.action.sectest.findings": "Rilievi del test registrati",
  "configurazione.audit.action.sectest.config": "Configurazione dei test di sicurezza cambiata",
  "configurazione.audit.action.requirement.bulk_verified": "Requisiti verificati in blocco da un test di sicurezza",
  "configurazione.audit.action.requirement.bulk_accept": "Requisiti accettati in blocco",
  "configurazione.audit.action.requirement.bulk_ready": "Requisiti segnati come realizzati in blocco",
} satisfies Source;
