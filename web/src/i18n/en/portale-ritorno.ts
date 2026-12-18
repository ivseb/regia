import type { Translation } from "../types";
import type it from "../it/portale-ritorno";

export default {
  "portale.ritorno.whyBack": "Why it came back to you",
  "portale.ritorno.whyOutcome": "Why it is “{phase}”",
  "portale.ritorno.byWhen": "Written by {name} on {when}, moving from “{from}”.",
  "portale.ritorno.when": "Written on {when}, moving from “{from}”.",
  "portale.ritorno.whatNow": "Reply below (and fix the request with “Edit the request” if needed), then send it again.",
  "portale.ritorno.edit": "Edit the request",
  "portale.ritorno.editHint":
    "The form opens already filled in: change what is needed and send it again at the last step, or save it and send it later.",
  "portale.ritorno.editTitle": "Edit the request",
  "portale.ritorno.editIntro":
    "The form is filled in with what you wrote. Change what is needed: send it again at the last step, or save it and it stays a draft until you send it.",
  "portale.ritorno.saveEdit": "Save the changes",
  "portale.ritorno.saveAndSend": "Save and {label}",
  "portale.ritorno.cancelEdit": "Discard the changes",
  "portale.azione.mancaInvio": "To send it you still need: {fields}.",
  "portale.azione.manca": "For “{label}” you still need: {fields}.",
  "portale.azione.bloccata": "“{label}” is not possible right now: {why}.",
  "portale.ritorno.edited": "Changes saved. When it is ready, send it.",
  "portale.ritorno.sponsor": "Sponsor",
  "portale.ritorno.sponsorHint":
    "Who, in your area, backs the request and decides whether to fund it. If you don't know, leave it empty: the demand manager, who collects and assesses requests, will set it.",
  "portale.ritorno.sponsorSearch": "Search by name",
  "portale.ritorno.sponsorResults": "People found",
  "portale.ritorno.sponsorNone": "Nobody found for “{text}”.",
  "portale.ritorno.sponsorChange": "Change",
  "portale.ritorno.sponsorChosen": "Chosen person",
  "portale.ritorno.sponsorLater": "The demand manager will set it",
  "portale.ritorno.sponsorYou": "You can set it yourself with “Edit the request”.",
} satisfies Translation<typeof it>;
