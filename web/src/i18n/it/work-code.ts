// Blocco «Codice» della scheda di un elemento: i commit che ne citano la chiave (area «lavoro»).
import type { Source } from "../types";

export default {
  "work.codice.titolo": "Codice",
  "work.codice.commit": "{n} commit",
  "work.codice.pullRequest": "PR n. {n}",
  "work.codice.rilasciato": "Rilasciato in {versione} il {data}, lead time {giorni} giorni.",
  "work.codice.rilasciatoOggi": "Rilasciato in {versione} il {data}, lead time inferiore a un giorno.",
  "work.codice.nonRilasciato": "Non ancora rilasciato in produzione.",
  "work.codice.apri": "Apri il commit {sha}",
} satisfies Source;
