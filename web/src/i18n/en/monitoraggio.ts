import type { Translation } from "../types";
import type it from "../it/monitoraggio";

export default {
  "monitoraggio.nav": "Monitoring",
  "monitoraggio.path": "Governance / Monitoring",
  "monitoraggio.title": "Monitoring",
  "monitoraggio.intro":
    "Only what is out of tolerance: indicators in warning or alarm and projects with a red light. What goes well does not show up.",
  "monitoraggio.indicatori": "Indicators out of threshold",
  "monitoraggio.indicatori.vuoto": "No indicator out of threshold.",
  "monitoraggio.progetti": "Projects out of tolerance",
  "monitoraggio.progetti.vuoto": "No project out of tolerance.",
  "monitoraggio.progetti.di": {
    one: "Out of {count} active project you can see.",
    other: "Out of {count} active projects you can see.",
  },
  "monitoraggio.budget": "Budgets to watch",
  "monitoraggio.budget.vuoto": "No project with a budget in alarm.",
  "monitoraggio.ambito.schedule": "Schedule",
  "monitoraggio.ambito.budget": "Budget",
  "monitoraggio.ambito.scope": "Scope",
  "monitoraggio.ambito.quality": "Quality",
  "monitoraggio.segnale.green": "Green",
  "monitoraggio.segnale.amber": "Amber",
  "monitoraggio.segnale.red": "Red",
  "monitoraggio.segnale.hidden": "Not visible",
  "monitoraggio.qualita.critical_vulns": "Open critical vulnerabilities",
  "monitoraggio.qualita.high_vulns": "Open high vulnerabilities",
  "monitoraggio.qualita.blocking_defects": "Blocking defects over the threshold",
  "monitoraggio.tuttoBene": "Everything within tolerance: nothing to look at today.",
  "monitoraggio.fuoriSoglia": "Indicators out of threshold",
  "monitoraggio.fuoriSoglia.n": { one: "{count} out of threshold", other: "{count} out of threshold" },
  "monitoraggio.fuoriSoglia.nessuno": "No indicator out of threshold",
  "monitoraggio.punto": "Monitoring: {name}",
  "monitoraggio.puntoNota": "Out of tolerance on: {ambiti}.",
} satisfies Translation<typeof it>;
