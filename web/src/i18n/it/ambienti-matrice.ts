// Viste per ambiente di DevSecOps: la matrice applicazioni × ambienti (pages/devsecops/EnvironmentsMatrix.tsx)
// e la scheda «Applicazioni» (pages/devsecops/Applicazioni.tsx).
import type { Source } from "../types";

export default {
  "ambienti.matrice.dove_gira": "Dove gira",
  "ambienti.matrice.aside": "le vulnerabilità sono quelle della versione che gira",
  "ambienti.matrice.servizio": "Servizio",
  "ambienti.matrice.produzione": "produzione",
  "ambienti.matrice.rami": "Rami",
  "ambienti.matrice.in_arrivo": "in arrivo",
  "ambienti.matrice.in_arrivo_title":
    "L'ultima analisi di ogni ramo negli ultimi 60 giorni: è ciò che sta arrivando e non entra nei numeri degli ambienti.",
  "ambienti.matrice.da_giorni": { zero: "da oggi", one: "da {count} giorno", other: "da {count} giorni" },
  "ambienti.matrice.gira_dal": "Gira qui dal {day}",
  "ambienti.matrice.critiche": { one: "{count} critica", other: "{count} critiche" },
  "ambienti.matrice.alte": { one: "{count} alta", other: "{count} alte" },
  "ambienti.matrice.correggibili": {
    zero: "Nessuna critica ha già una correzione",
    one: "{count} critica ha già una correzione",
    other: "{count} critiche hanno già una correzione",
  },
  "ambienti.matrice.kev": { one: "{count} usata in attacchi nel mondo", other: "{count} usate in attacchi nel mondo" },
  "ambienti.matrice.nessuna_grave": "nessuna critica o alta",
  "ambienti.matrice.analizzata": "analizzata {quando}",
  "ambienti.matrice.ramo_analizzato": "analizzato {quando}",
  "ambienti.matrice.mai_analizzata": "mai analizzata",
  "ambienti.matrice.altra_analisi": "analizzata invece la {version}, {quando}: non risulta in questo ambiente",
  "ambienti.matrice.mai_analizzata_title": "Nessuna analisi di questa versione: non vuol dire che sia pulita.",
  "ambienti.matrice.fallito": "deploy della {version} fallito il {day}: gira ancora questa",
  "ambienti.matrice.non_gira": "non gira in nessun ambiente",
  "ambienti.matrice.senza_applicazione": "Servizi senza applicazione",
  "ambienti.matrice.n_servizi": { one: "{count} servizio", other: "{count} servizi" },
  "ambienti.matrice.apri_scheda": "Apri la scheda dell'applicazione",
  "ambienti.matrice.solo_miei": "Solo i miei team",
} satisfies Source;
