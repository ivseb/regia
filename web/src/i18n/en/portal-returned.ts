// Traduzione inglese di it/portal-returned.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/portal-returned";

export default {
  "portal.ritorno.whyBack": "Why it came back to you",
  "portal.ritorno.whyOutcome": "Why it is “{phase}”",
  "portal.ritorno.byWhen": "Written by {name} on {when}, moving from “{from}”.",
  "portal.ritorno.when": "Written on {when}, moving from “{from}”.",
  "portal.ritorno.whatNow": "Reply below (and fix the request with “Edit the request” if needed), then send it again.",
  "portal.ritorno.edit": "Edit the request",
  "portal.ritorno.editHint":
    "The form opens already filled in: change what is needed and send it again at the last step, or save it and send it later.",
  "portal.ritorno.editTitle": "Edit the request",
  "portal.ritorno.editIntro":
    "The form is filled in with what you wrote. Change what is needed: send it again at the last step, or save it and it stays a draft until you send it.",
  "portal.ritorno.saveEdit": "Save the changes",
  "portal.ritorno.saveAndSend": "Save and {label}",
  "portal.ritorno.cancelEdit": "Discard the changes",
  "portal.azione.mancaInvio": "To send it you still need: {fields}.",
  "portal.azione.manca": "For “{label}” you still need: {fields}.",
  "portal.azione.bloccata": "“{label}” is not possible right now: {why}.",
  "portal.ritorno.edited": "Changes saved. When it is ready, send it.",
  "portal.ritorno.sponsor": "Sponsor",
  "portal.ritorno.sponsorHint":
    "Who, in your area, backs the request and decides whether to fund it. If you don't know, leave it empty: the demand manager, who collects and assesses requests, will set it.",
  "portal.ritorno.sponsorSearch": "Search by name",
  "portal.ritorno.sponsorResults": "People found",
  "portal.ritorno.sponsorNone": "Nobody found for “{text}”.",
  "portal.ritorno.sponsorChange": "Change",
  "portal.ritorno.sponsorChosen": "Chosen person",
  "portal.ritorno.sponsorLater": "The demand manager will set it",
  "portal.ritorno.sponsorYou": "You can set it yourself with “Edit the request”.",
} satisfies Translation<typeof it>;
