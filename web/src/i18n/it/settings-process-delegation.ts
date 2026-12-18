// Testi dei gruppi di chiavi «settings.homeSetup.», «settings.processDelegation.».
import type { Source } from "../types";

export default {
  // Inizia da qui: una sola guida, con i passi dell'ex percorso guidato
  "settings.homeSetup.ingresso":
    "I passi per mettere in piedi l'organizzazione, con cosa manca e cosa non torna. Per organizzazioni nuove e già attive.",
  "settings.homeSetup.step.spazi.title": "Spazi di lavoro",
  "settings.homeSetup.step.spazi.text":
    "I contenitori di richieste, lavoro e documenti. Ogni spazio ha un responsabile.",
  "settings.homeSetup.step.spazi.done": {
    one: "{count} spazio, con il suo responsabile.",
    other: "{count} spazi, ognuno con il suo responsabile.",
  },
  "settings.homeSetup.step.spazi.todo": "Manca uno spazio, oppure qualcuno non ha ancora un responsabile.",
  "settings.homeSetup.step.valutazioni.title": "Valutazioni e approvazioni",
  "settings.homeSetup.step.valutazioni.text":
    "Chi valuta e chi approva, e quando scatta. Le valutazioni si aprono dalle regole dei processi; le approvazioni dai passaggi di fase.",
  "settings.homeSetup.step.valutazioni.done":
    "Valutazioni e approvazioni sono state definite, o portate da un modello.",
  "settings.homeSetup.step.valutazioni.todo":
    "Nessuna valutazione né regola di approvazione: definiscile o applica un modello.",

  // 4. Processi senza delega
  "settings.processDelegation.senzaDelega.titolo": "Ti serve la delega dei Processi",
  "settings.processDelegation.senzaDelega.testo":
    "I processi li vede e li modifica chi ha la delega dell'area Processi, o di un singolo processo. Chiedila a {nomi}: la assegna in Configurazione → Persone → Responsabili.",
} satisfies Source;
