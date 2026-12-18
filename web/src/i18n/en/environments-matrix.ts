// Traduzione inglese di it/environments-matrix.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "environments.matrice.dove_gira": "Where it runs",
  "environments.matrice.aside": "vulnerabilities are those of the version that is running",
  "environments.matrice.servizio": "Service",
  "environments.matrice.produzione": "production",
  "environments.matrice.rami": "Branches",
  "environments.matrice.in_arrivo": "coming up",
  "environments.matrice.in_arrivo_title":
    "The latest scan of each branch in the last 60 days: it is what is coming up and is not counted in the environment figures.",
  "environments.matrice.da_giorni": { zero: "since today", one: "for {count} day", other: "for {count} days" },
  "environments.matrice.gira_dal": "Running here since {day}",
  "environments.matrice.critiche": { one: "{count} critical", other: "{count} critical" },
  "environments.matrice.alte": { one: "{count} high", other: "{count} high" },
  "environments.matrice.correggibili": {
    zero: "No critical one has a fix yet",
    one: "{count} critical one already has a fix",
    other: "{count} critical ones already have a fix",
  },
  "environments.matrice.kev": { one: "{count} used in attacks worldwide", other: "{count} used in attacks worldwide" },
  "environments.matrice.nessuna_grave": "no critical or high",
  "environments.matrice.analizzata": "scanned {quando}",
  "environments.matrice.ramo_analizzato": "scanned {quando}",
  "environments.matrice.mai_analizzata": "never scanned",
  "environments.matrice.altra_analisi": "{version} was analysed instead, {quando}: not seen in this environment",
  "environments.matrice.mai_analizzata_title": "This version has never been scanned: that does not mean it is clean.",
  "environments.matrice.fallito": "deployment of {version} failed on {day}: this one is still running",
  "environments.matrice.non_gira": "not running in any environment",
  "environments.matrice.senza_applicazione": "Services without an application",
  "environments.matrice.n_servizi": { one: "{count} service", other: "{count} services" },
  "environments.matrice.apri_scheda": "Open the application page",
  "environments.matrice.solo_miei": "Only my teams",
} satisfies Source;
