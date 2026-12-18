// Traduzione inglese di it/work-code.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/work-code";

export default {
  "work.codice.titolo": "Code",
  "work.codice.commit": "{n} commits",
  "work.codice.pullRequest": "PR #{n}",
  "work.codice.released": "Released in {versione} on {data}, lead time {giorni} days.",
  "work.codice.releasedToday": "Released in {versione} on {data}, lead time under a day.",
  "work.codice.notReleased": "Not yet released to production.",
  "work.codice.open": "Open commit {sha}",
} satisfies Translation<typeof it>;
