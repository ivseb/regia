// Scheda dell'elemento e regole (accordatura 2, A): un solo «Modifica», la sola lettura spiegata una volta, i passaggi all'indietro chiari.
import type { Source } from "../types";

export default {
  "accordatura2.a.edit": "Modifica",
  "accordatura2.a.inApproval": "In approvazione: per modificare, ritira la richiesta di approvazione.",
  "accordatura2.a.closedFinal": "È chiuso: non si modifica più.",
  "accordatura2.a.closedFinalCorrect":
    "È chiuso: non si modifica più. Chi amministra il processo può correggere la fase da «Altro».",
  "accordatura2.a.back.phase": "Torna in «{phase}»: chi l'aveva mandata la corregge e la rimanda.",
  "accordatura2.a.back.phaseWork": "Torna in «{phase}»: si riprende da lì.",
  "accordatura2.a.back.resume": "Riprende da «{phase}»: la fase di prima non si perde.",
  "accordatura2.a.back.pause": "Si ferma in «{phase}» senza perdere la fase: si riprende quando serve.",
  "accordatura2.a.back.reject": "La chiude: non si farà.",
  "accordatura2.a.back.close": "La chiude senza portarla a termine.",
  "accordatura2.a.back.phaseM": "Torna in «{phase}»: chi l'aveva mandato lo corregge e lo rimanda.",
  "accordatura2.a.back.rejectM": "Lo chiude: non si farà.",
  "accordatura2.a.back.closeM": "Lo chiude senza portarlo a termine.",
  "accordatura2.a.deferExplainAtti":
    "«Rinvia» porta il punto a un'altra seduta. «Respingi» resta agli atti della seduta: la richiesta non si chiude da qui.",
  "accordatura2.a.deferExplain":
    "«Rinvia» rimanda la decisione a un'altra seduta: la richiesta resta dov'è. «Respingi» invece la chiude: non si farà.",
} satisfies Source;
