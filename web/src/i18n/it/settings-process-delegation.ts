// Testi dei gruppi di chiavi «settings.homeSetup.», «settings.processDelegation.».
import type { Source } from "../types";

export default {
  // Inizia da qui: una sola guida, con i passi dell'ex percorso guidato
  "settings.homeSetup.ingresso":
    "I passi per mettere in piedi l'organizzazione, con cosa manca e cosa non torna. Per organizzazioni nuove e già attive.",

  // 4. Processi senza delega
  "settings.processDelegation.noDelegate.titolo": "Ti serve la delega dei Processi",
  "settings.processDelegation.noDelegate.testo":
    "I processi li vede e li modifica chi ha la delega dell'area Processi, o di un singolo processo. Chiedila a {nomi}: la assegna in Configurazione → Persone → Responsabili.",
} satisfies Source;
