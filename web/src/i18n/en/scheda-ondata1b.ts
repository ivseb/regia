// Sintesi della richiesta: budget non approvato e stima oltre l'approvato.
import type { Translation } from "../types";
import type it from "../it/scheda-ondata1b";

export default {
  "scheda.action.estimate_over": "The estimate is {amount} above the approved amount: a new approval is needed",
  "scheda.action.budget_unapproved": "Budget not approved",
} satisfies Translation<typeof it>;
