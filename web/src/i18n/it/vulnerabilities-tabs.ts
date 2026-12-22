// Le schede della pagina Vulnerabilità (pages/vulnerabilities/Vulnerabilities.tsx): cinque schede fisse, «Campagne»
// solo se ce n'è almeno una, «Operazioni» raggiungibile da un collegamento; e il segno sulle righe
// dell'elenco quando una pull request dei robot delle dipendenze chiude la vulnerabilità.
import type { Source } from "../types";

export default {
  "vulnerabilities.schede.decisions_explain":
    "Qui stanno le scelte fatte su vulnerabilità che non si correggono subito. Un'eccezione accetta il rischio per un tempo limitato: «accettiamo il rischio fino al 30 giugno perché il servizio verrà spento». Una dichiarazione di triage (VEX) dice che la vulnerabilità non riguarda il servizio: «non ci tocca, il codice vulnerabile non viene chiamato», e vale per tutti i servizi uguali.",
  "vulnerabilities.schede.pr_open": "PR aperta",
  "vulnerabilities.schede.pr_open_towards": "PR aperta → {to}",
  "vulnerabilities.schede.pr_title": "Un aggiornamento delle dipendenze aperto su questo servizio la chiude: {title}",
  "vulnerabilities.schede.pr_others": { one: "+{count} altra", other: "+{count} altre" },
} satisfies Source;
