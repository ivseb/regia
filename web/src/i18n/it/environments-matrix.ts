// Viste per ambiente di DevSecOps: la matrice applicazioni × ambienti (pages/devsecops/EnvironmentsMatrix.tsx)
// e la scheda «Applicazioni» (pages/devsecops/Applicazioni.tsx).
import type { Source } from "../types";

export default {
  "environments.matrice.dove_gira": "Dove gira",
  "environments.matrice.aside": "le vulnerabilità sono quelle della versione che gira",
  "environments.matrice.servizio": "Servizio",
  "environments.matrice.produzione": "produzione",
  "environments.matrice.rami": "Rami",
  "environments.matrice.in_arrivo": "in arrivo",
  "environments.matrice.in_arrivo_title":
    "L'ultima analisi di ogni ramo negli ultimi 60 giorni: è ciò che sta arrivando e non entra nei numeri degli ambienti.",
  "environments.matrice.da_giorni": { zero: "da oggi", one: "da {count} giorno", other: "da {count} giorni" },
  "environments.matrice.gira_dal": "Gira qui dal {day}",
  "environments.matrice.critiche": { one: "{count} critica", other: "{count} critiche" },
  "environments.matrice.alte": { one: "{count} alta", other: "{count} alte" },
  "environments.matrice.correggibili": {
    zero: "Nessuna critica ha già una correzione",
    one: "{count} critica ha già una correzione",
    other: "{count} critiche hanno già una correzione",
  },
  "environments.matrice.kev": {
    one: "{count} usata in attacchi nel mondo",
    other: "{count} usate in attacchi nel mondo",
  },
  "environments.matrice.nessuna_grave": "nessuna critica o alta",
  "environments.matrice.analizzata": "analizzata {quando}",
  "environments.matrice.ramo_analizzato": "analizzato {quando}",
  "environments.matrice.mai_analizzata": "mai analizzata",
  "environments.matrice.altra_analisi": "analizzata invece la {version}, {quando}: non risulta in questo ambiente",
  "environments.matrice.mai_analizzata_title": "Nessuna analisi di questa versione: non vuol dire che sia pulita.",
  "environments.matrice.fallito": "deploy della {version} fallito il {day}: gira ancora questa",
  "environments.matrice.non_gira": "non gira in nessun ambiente",
  "environments.matrice.senza_applicazione": "Servizi senza applicazione",
  "environments.matrice.n_servizi": { one: "{count} servizio", other: "{count} servizi" },
  "environments.matrice.apri_scheda": "Apri la scheda dell'applicazione",
  "environments.matrice.solo_miei": "Solo i miei team",
} satisfies Source;
