// “Who approves”: decision deadline and roles open requests don't have (usability review, G4 and G8).
import type { Translation } from "../types";
import type it from "../it/chi-approva-scadenza";

export default {
  "chi.approva.scadenza.label": "To be decided within (business days)",
  "chi.approva.scadenza.aiuto":
    "Empty or 0: no deadline. Once it passes, the approvers, the requester and the owners of this approval flow get a notice.",
  "chi.approva.scadenza.giorni": {
    one: "To be decided within {count} business day.",
    other: "To be decided within {count} business days.",
  },
  "chi.approva.scadenza.nessuna": "No deadline for the decision.",
  "chi.approva.cambia.scadenza": "The decision deadline goes from {prima} to {dopo} business days (0 = none).",
  "chi.approva.cambia.scadenzaTolta": "The decision will no longer have a deadline.",
  "chi.approva.cambia.ruoloMancante": {
    one: "Note: {count} {cosa} in progress doesn't have “{role}”. Asking for approval would stop until someone assigns it.",
    other:
      "Note: {count} {cosa} in progress don't have “{role}”. Asking for approval would stop until someone assigns it.",
  },
} satisfies Translation<typeof it>;
