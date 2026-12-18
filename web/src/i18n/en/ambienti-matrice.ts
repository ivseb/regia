// DevSecOps per-environment views: the applications × environments matrix (pages/devsecops/EnvironmentsMatrix.tsx)
// and the "Applications" tab (pages/devsecops/Applicazioni.tsx).
import type { Source } from "../types";

export default {
  "ambienti.matrice.dove_gira": "Where it runs",
  "ambienti.matrice.aside": "vulnerabilities are those of the version that is running",
  "ambienti.matrice.servizio": "Service",
  "ambienti.matrice.produzione": "production",
  "ambienti.matrice.rami": "Branches",
  "ambienti.matrice.in_arrivo": "coming up",
  "ambienti.matrice.in_arrivo_title":
    "The latest scan of each branch in the last 60 days: it is what is coming up and is not counted in the environment figures.",
  "ambienti.matrice.da_giorni": { zero: "since today", one: "for {count} day", other: "for {count} days" },
  "ambienti.matrice.gira_dal": "Running here since {day}",
  "ambienti.matrice.critiche": { one: "{count} critical", other: "{count} critical" },
  "ambienti.matrice.alte": { one: "{count} high", other: "{count} high" },
  "ambienti.matrice.correggibili": {
    zero: "No critical one has a fix yet",
    one: "{count} critical one already has a fix",
    other: "{count} critical ones already have a fix",
  },
  "ambienti.matrice.kev": { one: "{count} used in attacks worldwide", other: "{count} used in attacks worldwide" },
  "ambienti.matrice.nessuna_grave": "no critical or high",
  "ambienti.matrice.analizzata": "scanned {quando}",
  "ambienti.matrice.ramo_analizzato": "scanned {quando}",
  "ambienti.matrice.mai_analizzata": "never scanned",
  "ambienti.matrice.altra_analisi": "{version} was analysed instead, {quando}: not seen in this environment",
  "ambienti.matrice.mai_analizzata_title": "This version has never been scanned: that does not mean it is clean.",
  "ambienti.matrice.fallito": "deployment of {version} failed on {day}: this one is still running",
  "ambienti.matrice.non_gira": "not running in any environment",
  "ambienti.matrice.senza_applicazione": "Services without an application",
  "ambienti.matrice.n_servizi": { one: "{count} service", other: "{count} services" },
  "ambienti.matrice.apri_scheda": "Open the application page",
  "ambienti.matrice.solo_miei": "Only my teams",
} satisfies Source;
