// Come si arriva alle domande aperte nella pagina di una richiesta: con un collegamento (l'ancora) o da un pulsante.
import { announceRemedy, takeRemedy } from "../../components/Remedy";

export const QUESTIONS_ID = "domande-aperte";
const KIND = "questions";

/** Va marcata così la domanda da portare in vista. */
export const questionsTarget = { "data-rimedio": KIND };

/** Porta in vista le domande, quando la Sintesi è già aperta. */
export const showQuestions = () => announceRemedy({ kind: KIND });

/** Da un'altra scheda, o dalla vista breve: prima si apre la Sintesi, dove stanno le domande. */
export function openQuestions(onTab: (t: "summary") => void) {
  onTab("summary");
  showQuestions();
}

/** Chi arriva è venuto per le domande: lo dicono il pulsante appena premuto o l'indirizzo. */
export const cameForQuestions = () => !!takeRemedy(KIND) || window.location.hash === `#${QUESTIONS_ID}`;
