// Traduzione inglese di it/environments-matrix.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "environments.matrice.where_runs": "Where it runs",
  "environments.matrice.aside": "vulnerabilities are those of the version that is running",
  "environments.matrice.servizio": "Service",
  "environments.matrice.produzione": "production",
  "environments.matrice.rami": "Branches",
  "environments.matrice.incoming": "coming up",
  "environments.matrice.incoming_title":
    "The latest scan of each branch in the last 60 days: it is what is coming up and is not counted in the environment figures.",
  "environments.matrice.from_days": { zero: "since today", one: "for {count} day", other: "for {count} days" },
  "environments.matrice.runs_since": "Running here since {day}",
  "environments.matrice.critiche": { one: "{count} critical", other: "{count} critical" },
  "environments.matrice.high_pl": { one: "{count} high", other: "{count} high" },
  "environments.matrice.fixable": {
    zero: "No critical one has a fix yet",
    one: "{count} critical one already has a fix",
    other: "{count} critical ones already have a fix",
  },
  "environments.matrice.kev": { one: "{count} used in attacks worldwide", other: "{count} used in attacks worldwide" },
  "environments.matrice.none_severe": "no critical or high",
  "environments.matrice.analyzed": "scanned {quando}",
  "environments.matrice.analyzed_branch": "scanned {quando}",
  "environments.matrice.never_analyzed": "never scanned",
  "environments.matrice.other_analysis": "{version} was analysed instead, {quando}: not seen in this environment",
  "environments.matrice.never_analyzed_title": "This version has never been scanned: that does not mean it is clean.",
  "environments.matrice.fallito": "deployment of {version} failed on {day}: this one is still running",
  "environments.matrice.does_not_run": "not running in any environment",
  "environments.matrice.no_application": "Services without an application",
  "environments.matrice.n_services": { one: "{count} service", other: "{count} services" },
  "environments.matrice.open_tab": "Open the application page",
  "environments.matrice.only_mine": "Only my teams",
} satisfies Source;
