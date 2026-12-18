// Testi dei gruppi di chiavi «settings.homeSetup.», «settings.processDelegation.».
import type { Source } from "../types";

export default {
  // Inizia da qui: una sola guida, con i passi dell'ex percorso guidato
  "settings.homeSetup.ingresso":
    "I passi per mettere in piedi l'organizzazione, con cosa manca e cosa non torna. Per organizzazioni nuove e già attive.",
  "settings.homeSetup.step.spaces.title": "Spazi di lavoro",
  "settings.homeSetup.step.spaces.text":
    "I contenitori di richieste, lavoro e documenti. Ogni spazio ha un responsabile.",
  "settings.homeSetup.step.spaces.done": {
    one: "{count} spazio, con il suo responsabile.",
    other: "{count} spazi, ognuno con il suo responsabile.",
  },
  "settings.homeSetup.step.spaces.todo": "Manca uno spazio, oppure qualcuno non ha ancora un responsabile.",
  "settings.homeSetup.step.assessments.title": "Valutazioni e approvazioni",
  "settings.homeSetup.step.assessments.text":
    "Chi valuta e chi approva, e quando scatta. Le valutazioni si aprono dalle regole dei processi; le approvazioni dai passaggi di fase.",
  "settings.homeSetup.step.assessments.done":
    "Valutazioni e approvazioni sono state definite, o portate da un modello.",
  "settings.homeSetup.step.assessments.todo":
    "Nessuna valutazione né regola di approvazione: definiscile o applica un modello.",

  // 4. Processi senza delega
  "settings.processDelegation.senzaDelega.titolo": "Ti serve la delega dei Processi",
  "settings.processDelegation.senzaDelega.testo":
    "I processi li vede e li modifica chi ha la delega dell'area Processi, o di un singolo processo. Chiedila a {nomi}: la assegna in Configurazione → Persone → Responsabili.",
} satisfies Source;
