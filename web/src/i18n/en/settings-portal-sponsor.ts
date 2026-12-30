// Traduzione inglese di it/settings-portal-sponsor.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-portal-sponsor";

export default {
  "settings.portale.sponsor.title": "Sponsor",
  "settings.portale.sponsor.hint":
    "The sponsor backs the request and approves it. Without a sponsor the request stops before approval: choose who sets it.",
  "settings.portale.sponsor.mode.later": "The demand manager sets it",
  "settings.portale.sponsor.mode.requester": "The requester sets it in the form",
  "settings.portale.sponsor.mode.unit_manager": "The head of the requesting unit",
  "settings.portale.sponsor.mode.member": "Always the same person",
  "settings.portale.sponsor.modeHint.later":
    "The requester reads that the demand manager will set it during the assessment.",
  "settings.portale.sponsor.modeHint.requester":
    "In the first step the requester searches for the person by name. If unknown, they leave it empty and the demand manager sets it.",
  "settings.portale.sponsor.modeHint.unit_manager":
    "The head of the unit chosen in the form (Organisation → Units) or, if there is none or the request is theirs, the head of the unit above. With nobody, the demand manager sets it.",
  "settings.portale.sponsor.modeHint.member": "Suited when a single executive approves all requests of this type.",
  "settings.portale.sponsor.person": "Person acting as sponsor",
} satisfies Translation<typeof it>;
