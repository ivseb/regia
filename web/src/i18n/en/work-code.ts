// Traduzione inglese di it/work-code.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/work-code";

export default {
  "work.codice.titolo": "Code",
  "work.codice.commit": "{n} commits",
  "work.codice.pullRequest": "PR #{n}",
  "work.codice.rilasciato": "Released in {versione} on {data}, lead time {giorni} days.",
  "work.codice.rilasciatoOggi": "Released in {versione} on {data}, lead time under a day.",
  "work.codice.nonRilasciato": "Not yet released to production.",
  "work.codice.apri": "Open commit {sha}",
} satisfies Translation<typeof it>;
