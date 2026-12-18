import type { Translation } from "../types";
import type it from "../it/configurazione-portale-sponsor";

export default {
  "configurazione.portale.sponsor.title": "Sponsor",
  "configurazione.portale.sponsor.hint":
    "The sponsor backs the request and approves it. Without a sponsor the request stops before approval: choose who sets it.",
  "configurazione.portale.sponsor.mode.later": "The demand manager sets it",
  "configurazione.portale.sponsor.mode.requester": "The requester sets it in the form",
  "configurazione.portale.sponsor.mode.unit_manager": "The head of the requesting unit",
  "configurazione.portale.sponsor.mode.member": "Always the same person",
  "configurazione.portale.sponsor.modeHint.later":
    "The requester reads that the demand manager will set it during the assessment.",
  "configurazione.portale.sponsor.modeHint.requester":
    "In the first step the requester searches for the person by name. If unknown, they leave it empty and the demand manager sets it.",
  "configurazione.portale.sponsor.modeHint.unit_manager":
    "The head of the unit chosen in the form (Organisation → Units). Without a head, the demand manager sets it.",
  "configurazione.portale.sponsor.modeHint.member":
    "Suited when a single executive approves all requests of this type.",
  "configurazione.portale.sponsor.person": "Person acting as sponsor",
} satisfies Translation<typeof it>;
