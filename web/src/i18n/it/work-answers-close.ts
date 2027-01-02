// Valutazione che nessuno decide: si chiude con l'esito calcolato dalle risposte, oppure la esamina il team.
import type { Source } from "../types";

export default {
  "work.reviews.answersClose.willClose":
    "Quando la invii si chiude da sola: nessuno deve esaminarla. Con queste risposte l'esito è «{outcome}».",
  "work.reviews.answersClose.directives": {
    one: "La prescrizione proposta dalle risposte si considera accettata.",
    other: "Le {count} prescrizioni proposte dalle risposte si considerano accettate.",
  },
  "work.reviews.answersClose.notYet":
    "Quando la invii si chiude da sola, con l'esito calcolato dalle risposte. Mancano ancora risposte che servono a calcolarlo: se la invii così, la esamina il team {team}.",
  "work.reviews.answersClose.willGo": "Quando la invii la esamina il team {team}: {why}.",
  "work.reviews.answersClose.went": "Non si è chiusa da sola: {why}.",
  "work.reviews.answersClose.why.missing": "mancavano risposte che servono a calcolare l'esito",
  "work.reviews.answersClose.why.no_score": "il questionario non calcola un esito",
  "work.reviews.answersClose.why.no_outcome": "con queste risposte il questionario non propone un esito",
  "work.reviews.answersClose.why.directives":
    "le risposte propongono delle prescrizioni e una persona deve scegliere l'esito",
  "work.reviews.answersClose.why.no_directives":
    "l'esito calcolato vuole delle prescrizioni e dalle risposte non ne risulta nessuna",
  "work.reviews.answersClose.why.blocked": "la chiusura automatica non è riuscita",
  "work.reviews.answersClose.send": "Invia e chiudi",
  "work.reviews.answersClose.closed": "Chiusa dalle risposte · {when}",
  "work.reviews.answersClose.disputeHelp":
    "L'esito l'hanno calcolato le risposte. Scrivi perché non va bene: lo guarda il team {team}, che lo conferma o lo cambia. Finché non decide, la valutazione conta come aperta.",
  "work.reviews.answersClose.disputeSend": "Manda al team",
  "work.reviews.answersClose.previous": "Esito di prima: «{before}», calcolato dalle risposte",
  "work.elementsections.h.reviewClosedByAnswers":
    "{what} si è chiusa da sola con l'esito calcolato dalle risposte: {outcome}",
  "work.elementsections.h.reviewAnswersToTeam": "{what} non si è potuta chiudere da sola: la esamina il team {team}",
} satisfies Source;
