// Come si arriva alle domande aperte nella pagina di una richiesta: con un collegamento (l'ancora) o da un pulsante.
import { useSyncExternalStore } from "react";
import { REMEDY_EVENT, announceRemedy, takeRemedy, type RemedyEvent } from "../../components/Remedy";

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

/** Chiama `go` quando si preme un pulsante che porta alle domande e la pagina è già aperta. */
export function onQuestionsAsked(go: () => void): () => void {
  const hear = (e: Event) => {
    if ((e as RemedyEvent).detail.kind === KIND && takeRemedy(KIND)) go();
  };
  window.addEventListener(REMEDY_EVENT, hear);
  return () => window.removeEventListener(REMEDY_EVENT, hear);
}

// Chi sta già scrivendo una sua risposta non ha bisogno di un pulsante che ce lo porti: le domande e «Cosa faccio
// adesso» sono due pezzi separati della pagina, e questo è ciò che si dicono.
let writing = 0;
const listeners = new Set<() => void>();
const changeWriting = (by: number) => {
  writing += by;
  listeners.forEach((f) => f());
};

/** La casella di una propria risposta è aperta; restituisce come dire che si è chiusa. */
export function startAnswering(): () => void {
  changeWriting(1);
  return () => changeWriting(-1);
}

export const useAnswering = () =>
  useSyncExternalStore(
    (f) => {
      listeners.add(f);
      return () => listeners.delete(f);
    },
    () => writing > 0,
  );
