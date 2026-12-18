// Viste per ambiente di DevSecOps: la matrice applicazioni × ambienti (pages/devsecops/EnvironmentsMatrix.tsx)
// e la scheda «Applicazioni» (pages/devsecops/Applicazioni.tsx).
import type { Source } from "../types";

export default {
  "environments.matrice.where_runs": "Dove gira",
  "environments.matrice.aside": "le vulnerabilità sono quelle della versione che gira",
  "environments.matrice.servizio": "Servizio",
  "environments.matrice.produzione": "produzione",
  "environments.matrice.rami": "Rami",
  "environments.matrice.incoming": "in arrivo",
  "environments.matrice.incoming_title":
    "L'ultima analisi di ogni ramo negli ultimi 60 giorni: è ciò che sta arrivando e non entra nei numeri degli ambienti.",
  "environments.matrice.from_days": { zero: "da oggi", one: "da {count} giorno", other: "da {count} giorni" },
  "environments.matrice.runs_since": "Gira qui dal {day}",
  "environments.matrice.critiche": { one: "{count} critica", other: "{count} critiche" },
  "environments.matrice.high_pl": { one: "{count} alta", other: "{count} alte" },
  "environments.matrice.fixable": {
    zero: "Nessuna critica ha già una correzione",
    one: "{count} critica ha già una correzione",
    other: "{count} critiche hanno già una correzione",
  },
  "environments.matrice.kev": {
    one: "{count} usata in attacchi nel mondo",
    other: "{count} usate in attacchi nel mondo",
  },
  "environments.matrice.none_severe": "nessuna critica o alta",
  "environments.matrice.analyzed": "analizzata {quando}",
  "environments.matrice.analyzed_branch": "analizzato {quando}",
  "environments.matrice.never_analyzed": "mai analizzata",
  "environments.matrice.other_analysis": "analizzata invece la {version}, {quando}: non risulta in questo ambiente",
  "environments.matrice.never_analyzed_title": "Nessuna analisi di questa versione: non vuol dire che sia pulita.",
  "environments.matrice.fallito": "deploy della {version} fallito il {day}: gira ancora questa",
  "environments.matrice.does_not_run": "non gira in nessun ambiente",
  "environments.matrice.no_application": "Servizi senza applicazione",
  "environments.matrice.n_services": { one: "{count} servizio", other: "{count} servizi" },
  "environments.matrice.open_tab": "Apri la scheda dell'applicazione",
  "environments.matrice.only_mine": "Solo i miei team",
} satisfies Source;
