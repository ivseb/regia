// Sintesi della richiesta: budget non approvato e stima oltre l'approvato.
import type { Source } from "../types";

export default {
  "summary.action.estimate_over": "La stima supera l'importo approvato di {amount}: serve una nuova approvazione",
  "summary.action.estimate_over_budget":
    "La stima supera il budget approvato di {amount}: controlla che il lavoro sia stato ridotto",
  "summary.action.budget_unapproved": "Budget non approvato",
} satisfies Source;
