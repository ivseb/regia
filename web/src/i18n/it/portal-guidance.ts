// Testi dei gruppi di chiavi «portal.hints.», «portal.required.», «portal.progress.».
import type { Source } from "../types";

export default {
  // Portale: «Controlla e invia»
  "portal.hints.nonIndicata": "non indicata",
  "portal.hints.mancano": "Mancano: {cosa}.",
  "portal.hints.chiLaRiceve": "Chi la riceve dovrà chiedertelo.",
  "portal.hints.completa": "Completa",
  "portal.hints.inviaLoStesso": "Invia lo stesso",
  "portal.required.obbligatori": "Sono obbligatorie per inviare la richiesta.",
  "portal.required.vaiAl": "Vai a «{cosa}»",
  // Portale: con una bozza aperta della stessa voce.
  "portal.progress.chooseTitle": {
    one: "Hai già una richiesta di questo tipo in bozza",
    other: "Hai già {count} richieste di questo tipo in bozza",
  },
  "portal.progress.chooseIntro":
    "Puoi riprendere da dove avevi lasciato, oppure iniziare una richiesta nuova: la bozza resta com'è e la ritrovi nel portale.",
  "portal.progress.resumeNamed": "Riprendi «{title}»",
  "portal.progress.resume": "Riprendi",
  "portal.progress.startNew": "Inizia una richiesta nuova",
} satisfies Source;
