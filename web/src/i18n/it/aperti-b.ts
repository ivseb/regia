// Aperti B: verbi per tornare indietro, portale con descrizione e unità obbligatorie all'invio.
import type { Source } from "../types";

export default {
  "aperti.b.portale.obbligatori": "Sono obbligatorie per inviare la richiesta.",
  "aperti.b.portale.vaiAl": "Vai a «{cosa}»",
  "aperti.b.rinvia.approvazione":
    "«Rinvia» non decide: la richiesta resta dov'è o torna nella fase prevista dall'iter, e chi la segue riceve la tua motivazione. «Respingi» invece la chiude: non si farà.",
  "aperti.b.rinvia.altro":
    "«Rinvia» non è un no: torna a chi l'ha chiesta con la tua motivazione, e potrà essere chiesta di nuovo. «Respingi» dice di no a questa approvazione.",
  "aperti.b.rinvia.deroga":
    "«Rinvia» non è un no: la deroga torna a chi l'ha chiesta con la tua motivazione. «Respingi» la nega: il requisito resta da realizzare.",
  "aperti.b.back.withdraw": "La chiude su richiesta di chi l'ha chiesta: non si farà.",
  "aperti.b.back.withdrawM": "Lo chiude su richiesta di chi l'ha chiesto: non si farà.",
} satisfies Source;
