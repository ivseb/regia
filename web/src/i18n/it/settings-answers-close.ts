// Tipo di valutazione che nessuno decide: vale l'esito calcolato dalle risposte.
import type { Source } from "../types";

export default {
  "settings.review.answersClose.option": "Nessuno: vale l'esito calcolato dalle risposte",
  "settings.review.answersClose.hint":
    "Quando chi compila la invia, la valutazione si chiude da sola. Il team la esamina solo se l'esito non si può calcolare o se qualcuno non è d'accordo.",
  "settings.review.answersClose.summary": "Si chiude con l'esito calcolato dalle risposte",
  "settings.review.answersClose.gap": "Non sempre si chiude da sola: {why}. In quei casi la esamina il team.",
  "settings.review.answersClose.gap.unpublished": "il modello di questionario non è pubblicato",
  "settings.review.answersClose.gap.no_score": "il modello non ha soglie, o nessuna domanda dà punti",
  "settings.review.answersClose.gap.unknown_outcome": "una soglia del modello porta a un esito che qui non c'è",
  "settings.review.answersClose.gap.low_scores": "sotto la soglia più bassa il modello non propone un esito",
  "settings.review.answersClose.gap.directives":
    "le risposte possono proporre prescrizioni, e qui non c'è un solo esito «con prescrizioni»",
  "settings.audit.action.review.close_by_answers": "Valutazione chiusa con l'esito calcolato dalle risposte",
} satisfies Source;
