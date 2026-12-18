// Testi dei gruppi di chiavi «path.hint.», «path.requestRules.», «path.requestImpacts.».
import type { Source } from "../types";

export default {
  "path.hint.outsideAccount": {
    one: "{count} tappa facoltativa o non necessaria non è nel conto",
    other: "{count} tappe facoltative o non necessarie non sono nel conto",
  },
  // Regole di «Cosa succede dopo» e proposte della scorecard: i codici restano in un dettaglio per esperti.
  "path.requestRules.expert": "Come sono scritte le regole",
  "path.requestRules.expertHint": "Per chi configura i processi: le condizioni con i nomi dei dati.",
  "path.requestRules.expertLine": "{rule}: {when}",

  // «Coinvolgi un team» dalla sintesi, ed etichette visibili nel modulo dell'analisi.
  "path.requestImpacts.add": "Coinvolgi un team: aggiungi un impatto",
  "path.requestImpacts.addHint":
    "Scegli l'applicazione da modificare: il team che la segue riceve l'impatto da stimare.",
} satisfies Source;
