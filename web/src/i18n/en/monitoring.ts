// Traduzione inglese di it/monitoring.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/monitoring";

export default {
  "monitoring.nav": "Monitoring",
  "monitoring.path": "Governance / Monitoring",
  "monitoring.title": "Monitoring",
  "monitoring.intro":
    "Only what is out of tolerance: indicators in warning or alarm and projects with a red light. What goes well does not show up.",
  "monitoring.indicatori": "Indicators out of threshold",
  "monitoring.indicatori.vuoto": "No indicator out of threshold.",
  "monitoring.progetti": "Projects out of tolerance",
  "monitoring.progetti.vuoto": "No project out of tolerance.",
  "monitoring.progetti.di": {
    one: "Out of {count} active project you can see.",
    other: "Out of {count} active projects you can see.",
  },
  "monitoring.budget": "Budgets to watch",
  "monitoring.budget.vuoto": "No project with a budget in alarm.",
  "monitoring.ambito.schedule": "Schedule",
  "monitoring.ambito.budget": "Budget",
  "monitoring.ambito.scope": "Scope",
  "monitoring.ambito.quality": "Quality",
  "monitoring.segnale.green": "Green",
  "monitoring.segnale.amber": "Amber",
  "monitoring.segnale.red": "Red",
  "monitoring.segnale.hidden": "Not visible",
  "monitoring.qualita.critical_vulns": "Open critical vulnerabilities",
  "monitoring.qualita.high_vulns": "Open high vulnerabilities",
  "monitoring.qualita.blocking_defects": "Blocking defects over the threshold",
  "monitoring.allGood": "Everything within tolerance: nothing to look at today.",
  "monitoring.overThreshold": "Indicators out of threshold",
  "monitoring.overThreshold.n": { one: "{count} out of threshold", other: "{count} out of threshold" },
  "monitoring.overThreshold.nessuno": "No indicator out of threshold",
  "monitoring.punto": "Monitoring: {name}",
  "monitoring.notePoint": "Out of tolerance on: {ambiti}.",
} satisfies Translation<typeof it>;
