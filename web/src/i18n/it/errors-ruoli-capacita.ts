// Errori delle capacità dei ruoli: chi nomina un ruolo (internal/api/stakeholders_nomina.go).
import type { Source } from "../types";

export default {
  "errors.validation.stakeholders.not_appointer": "Questo ruolo lo assegna solo chi è indicato nella configurazione del ruolo (e l'amministratore).",
} satisfies Source;
