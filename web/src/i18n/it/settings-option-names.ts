// Nomi per lingua di fasi e opzioni dei campi (Configurazione → Campi e editor dei processi). Il nome
// resta canonico: condizioni, processi e codice lo citano; la traduzione è solo l'etichetta mostrata.
// Vedi docs/sviluppo/etichette-lingua.md.
import type { Source } from "../types";

export default {
  "settings.etichette.titolo": "Traduzioni",
  "settings.etichette.riassunto": "{n} su {total} in inglese",
  "settings.etichette.opzioniGuida":
    "Il nome in inglese di ogni valore, mostrato a chi usa l'interfaccia in inglese. Lasciato vuoto segue il nome italiano, che resta quello usato da condizioni e processi.",
  "settings.etichette.faseGuida":
    "Il nome in inglese della fase, mostrato a chi usa l'interfaccia in inglese. Lasciato vuoto segue il nome italiano, che resta quello usato da passaggi, condizioni e codice.",
  "settings.etichette.opzioneInglese": "Nome in inglese di «{name}»",
  "settings.etichette.faseInglese": "Nome in inglese",
  "settings.etichette.nomeItaliano": "Nome",
  "settings.etichette.inglese": "Inglese",
} satisfies Source;
