// Le schede della pagina Vulnerabilità (pages/Vulnerabilities.tsx): cinque schede fisse, «Campagne»
// solo se ce n'è almeno una, «Operazioni» raggiungibile da un collegamento; e il segno sulle righe
// dell'elenco quando una pull request dei robot delle dipendenze chiude la vulnerabilità.
import type { Source } from "../types";

export default {
  "vulnerabilita.schede.vulnerabilita": "Vulnerabilità",
  "vulnerabilita.schede.cve": "Per CVE",
  "vulnerabilita.schede.ambienti": "Per ambiente",
  "vulnerabilita.schede.correzioni": "Correzioni in corso",
  "vulnerabilita.schede.decisioni": "Decisioni",
  "vulnerabilita.schede.campagne": "Campagne",
  "vulnerabilita.schede.tutte_operazioni": "Tutte le operazioni",
  "vulnerabilita.schede.vai_elenco": "Vai all'elenco, sotto il cruscotto ↓",
  "vulnerabilita.schede.operazioni_titolo": "Operazioni",
  "vulnerabilita.schede.torna": "← torna alle vulnerabilità",
  "vulnerabilita.schede.sezione": "Sezione",
  "vulnerabilita.schede.sez_correzioni": "Correzioni",
  "vulnerabilita.schede.sez_aggiornamenti": "Aggiornamenti dei robot",
  "vulnerabilita.schede.correzioni_spiega": "Due strade per chiudere una vulnerabilità. Le correzioni le apre chi la gestisce, e Regia ne giudica l'esito. Gli aggiornamenti sono le pull request che i robot delle dipendenze, come Renovate, aprono da soli: basta controllarle e unirle.",
  "vulnerabilita.schede.decisioni_spiega": "Qui stanno le scelte fatte su vulnerabilità che non si correggono subito. Un'eccezione accetta il rischio per un tempo limitato: «accettiamo il rischio fino al 30 giugno perché il servizio verrà spento». Una dichiarazione di triage (VEX) dice che la vulnerabilità non riguarda il servizio: «non ci tocca, il codice vulnerabile non viene chiamato», e vale per tutti i servizi uguali.",
  "vulnerabilita.schede.pr_aperta": "PR aperta",
  "vulnerabilita.schede.pr_aperta_verso": "PR aperta → {to}",
  "vulnerabilita.schede.pr_title": "Un aggiornamento delle dipendenze aperto su questo servizio la chiude: {title}",
  "vulnerabilita.schede.pr_altre": { one: "+{count} altra", other: "+{count} altre" },
} satisfies Source;
