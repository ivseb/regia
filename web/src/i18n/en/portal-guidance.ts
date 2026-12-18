// Traduzione inglese di it/portal-guidance.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/portal-guidance";

export default {
  "portal.hints.nonIndicata": "not given",
  "portal.hints.mancano": "Missing: {cosa}.",
  "portal.hints.chiLaRiceve": "Whoever receives it will have to ask you.",
  "portal.hints.completa": "Complete it",
  "portal.hints.inviaLoStesso": "Send anyway",
  "portal.required.obbligatori": "They are required to send the request.",
  "portal.required.vaiAl": "Go to “{cosa}”",
  "portal.progress.chooseTitle": {
    one: "You already have a draft request of this kind",
    other: "You already have {count} draft requests of this kind",
  },
  "portal.progress.chooseIntro":
    "You can pick up where you left off, or start a new request: the draft stays as it is and you will find it in the portal.",
  "portal.progress.resumeNamed": "Resume “{title}”",
  "portal.progress.resume": "Resume",
  "portal.progress.startNew": "Start a new request",
} satisfies Translation<typeof it>;
