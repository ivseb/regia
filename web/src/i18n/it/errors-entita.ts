// Errori del registro delle entità e dei modelli delle notifiche (internal/modules/risk).
import type { Source } from "../types";

export default {
  // Errori
  "errors.validation.risk.entity_parent_self": "Un'entità non può essere madre di sé stessa.",
  "errors.validation.risk.entity_excluded_before_included": "La data di esclusione è prima di quella di inclusione.",
  "errors.validation.risk.notification_no_template": "Questo schema non ha un modello di notifica (DORA, NIS2 o notifiche volontarie).",
  "errors.validation.risk.voluntary_mandatory": "L'incidente va già notificato per obbligo secondo questo regime.",
  "errors.validation.risk.voluntary_regime_inactive": "Il regime DORA non è attivo in questa organizzazione.",
} satisfies Source;
