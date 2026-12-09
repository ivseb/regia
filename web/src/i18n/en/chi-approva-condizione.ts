import type { Translation } from "../types";
import type it from "../it/chi-approva-condizione";

export default {
  "chi.approva.condizione.se": "If {condition}",
  "chi.approva.condizione.aggiungi": "Add a condition to rule {n}",
  "chi.approva.condizione.titolo": "Only if (rule {n})",
  "chi.approva.condizione.vuota": "always, for every case of the rule",
  "chi.approva.condizione.togli": "Remove the condition from rule {n}",
  "chi.approva.condizione.aggiungiRegola": "Add a rule for a special case",
  "chi.approva.condizione.incompleta": "Write the rule's condition, or remove it.",
} satisfies Translation<typeof it>;
