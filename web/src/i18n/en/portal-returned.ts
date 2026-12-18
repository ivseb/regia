// Traduzione inglese di it/portal-returned.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/portal-returned";

export default {
  "portal.return.whyBack": "Why it came back to you",
  "portal.return.whyOutcome": "Why it is “{phase}”",
  "portal.return.byWhen": "Written by {name} on {when}, moving from “{from}”.",
  "portal.return.when": "Written on {when}, moving from “{from}”.",
  "portal.return.whatNow": "Reply below (and fix the request with “Edit the request” if needed), then send it again.",
  "portal.return.edit": "Edit the request",
  "portal.return.editHint":
    "The form opens already filled in: change what is needed and send it again at the last step, or save it and send it later.",
  "portal.return.editTitle": "Edit the request",
  "portal.return.editIntro":
    "The form is filled in with what you wrote. Change what is needed: send it again at the last step, or save it and it stays a draft until you send it.",
  "portal.return.saveEdit": "Save the changes",
  "portal.return.saveAndSend": "Save and {label}",
  "portal.return.cancelEdit": "Discard the changes",
  "portal.azione.missingSubmission": "To send it you still need: {fields}.",
  "portal.azione.manca": "For “{label}” you still need: {fields}.",
  "portal.azione.blocked": "“{label}” is not possible right now: {why}.",
  "portal.return.edited": "Changes saved. When it is ready, send it.",
  "portal.return.sponsor": "Sponsor",
  "portal.return.sponsorHint":
    "Who, in your area, backs the request and decides whether to fund it. If you don't know, leave it empty: the demand manager, who collects and assesses requests, will set it.",
  "portal.return.sponsorSearch": "Search by name",
  "portal.return.sponsorResults": "People found",
  "portal.return.sponsorNone": "Nobody found for “{text}”.",
  "portal.return.sponsorChange": "Change",
  "portal.return.sponsorChosen": "Chosen person",
  "portal.return.sponsorLater": "The demand manager will set it",
  "portal.return.sponsorYou": "You can set it yourself with “Edit the request”.",
} satisfies Translation<typeof it>;
