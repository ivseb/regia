// Traduzione inglese di it/whoApproves-deadline.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/whoApproves-deadline";

export default {
  "whoApproves.approva.scadenza.label": "To be decided within (business days)",
  "whoApproves.approva.scadenza.aiuto":
    "Empty or 0: no deadline. Once it passes, the approvers, the requester and the owners of this approval flow get a notice.",
  "whoApproves.approva.scadenza.giorni": {
    one: "To be decided within {count} business day.",
    other: "To be decided within {count} business days.",
  },
  "whoApproves.approva.scadenza.nessuna": "No deadline for the decision.",
  "whoApproves.approva.cambia.scadenza": "The decision deadline goes from {prima} to {dopo} business days (0 = none).",
  "whoApproves.approva.cambia.scadenzaTolta": "The decision will no longer have a deadline.",
  "whoApproves.approva.cambia.ruoloMancante": {
    one: "Note: {count} {cosa} in progress doesn't have “{role}”. Asking for approval would stop until someone assigns it.",
    other:
      "Note: {count} {cosa} in progress don't have “{role}”. Asking for approval would stop until someone assigns it.",
  },
} satisfies Translation<typeof it>;
