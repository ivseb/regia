// Nomi per lingua di fasi e opzioni dei campi (Configurazione → Campi e editor dei processi). Il nome
// resta canonico: condizioni, processi e codice lo citano; la traduzione è solo l'etichetta mostrata.
// Vedi docs/development/language-labels.md.
import type { Source } from "../types";

export default {
  "settings.etichette.titolo": "Traduzioni",
  "settings.etichette.summary": "{n} su {total} in inglese",
  "settings.etichette.optionsGuide":
    "Il nome in inglese di ogni valore, mostrato a chi usa l'interfaccia in inglese. Lasciato vuoto segue il nome italiano, che resta quello usato da condizioni e processi.",
  "settings.etichette.stageGuide":
    "Il nome in inglese della fase, mostrato a chi usa l'interfaccia in inglese. Lasciato vuoto segue il nome italiano, che resta quello usato da passaggi, condizioni e codice.",
  "settings.etichette.englishOption": "Nome in inglese di «{name}»",
  "settings.etichette.stageEnglish": "Nome in inglese",
  "settings.etichette.italianName": "Nome",
  "settings.etichette.inglese": "Inglese",
} satisfies Source;
