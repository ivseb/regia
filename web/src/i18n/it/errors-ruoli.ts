// Errori dell'editor dei ruoli nella scheda (internal/api/stakeholders.go).
import type { Source } from "../types";

export default {
  "errors.validation.stakeholder_holder": "Indica una persona o un gruppo.",
  "errors.validation.stakeholder_confidential": "La richiesta ha l'accesso ristretto e chi hai scelto non la vede: aggiungilo prima in «Chi la vede».",
} satisfies Source;
