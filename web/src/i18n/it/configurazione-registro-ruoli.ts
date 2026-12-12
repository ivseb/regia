// Registro di audit: etichette delle azioni dell'editor dei ruoli nella scheda (internal/api/stakeholders.go).
import type { Source } from "../types";

export default {
  "configurazione.audit.action.element.stakeholder.set": "Ruolo assegnato su un elemento",
  "configurazione.audit.action.element.stakeholder.remove": "Ruolo tolto da un elemento",
  "configurazione.audit.action.stakeholder_role.capabilities": "Capacità del ruolo modificate",
} satisfies Source;
