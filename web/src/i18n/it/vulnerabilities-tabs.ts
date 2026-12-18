// Le schede della pagina Vulnerabilità (pages/Vulnerabilities.tsx): cinque schede fisse, «Campagne»
// solo se ce n'è almeno una, «Operazioni» raggiungibile da un collegamento; e il segno sulle righe
// dell'elenco quando una pull request dei robot delle dipendenze chiude la vulnerabilità.
import type { Source } from "../types";

export default {
  "vulnerabilities.schede.decisioni_spiega":
    "Qui stanno le scelte fatte su vulnerabilità che non si correggono subito. Un'eccezione accetta il rischio per un tempo limitato: «accettiamo il rischio fino al 30 giugno perché il servizio verrà spento». Una dichiarazione di triage (VEX) dice che la vulnerabilità non riguarda il servizio: «non ci tocca, il codice vulnerabile non viene chiamato», e vale per tutti i servizi uguali.",
  "vulnerabilities.schede.pr_aperta": "PR aperta",
  "vulnerabilities.schede.pr_aperta_verso": "PR aperta → {to}",
  "vulnerabilities.schede.pr_title": "Un aggiornamento delle dipendenze aperto su questo servizio la chiude: {title}",
  "vulnerabilities.schede.pr_altre": { one: "+{count} altra", other: "+{count} altre" },
} satisfies Source;
