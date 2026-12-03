// Registro di audit: fornitori delegati e affidamenti delle applicazioni (internal/api/fornitori.go).
import type { Source } from "../types";

export default {
  "configurazione.audit.action.supplier.create": "Fornitore aggiunto",
  "configurazione.audit.action.supplier.update": "Fornitore modificato",
  "configurazione.audit.action.supplier.assign": "Applicazione affidata a un fornitore",
  "configurazione.audit.action.supplier.revoke": "Affidamento a un fornitore revocato",
} satisfies Source;
