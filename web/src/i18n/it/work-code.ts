// Blocco «Codice» della scheda di un elemento: i commit che ne citano la chiave (area «lavoro»).
import type { Source } from "../types";

export default {
  "work.codice.titolo": "Codice",
  "work.codice.commit": "{n} commit",
  "work.codice.pullRequest": "PR n. {n}",
  "work.codice.released": "Rilasciato in {versione} il {data}, lead time {giorni} giorni.",
  "work.codice.releasedToday": "Rilasciato in {versione} il {data}, lead time inferiore a un giorno.",
  "work.codice.notReleased": "Non ancora rilasciato in produzione.",
  "work.codice.open": "Apri il commit {sha}",
} satisfies Source;
