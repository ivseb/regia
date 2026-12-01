import type { Translation } from "../types";
import type it from "../it/configurazione-automazioni";

export default {
  "configurazione.automazioni.titolo": "Automations",
  "configurazione.automazioni.processi": "Processes",
  "configurazione.automazioni.intro":
    "Process rules (“When… then…”) work on their own: here you see every time a rule fired on an item and how it went, and you decide when timed and recurring rules run. Rules are written in the processes.",
  "configurazione.automazioni.impostazioni": "Settings",
  "configurazione.automazioni.accese": "Timed and recurring rules on",
  "configurazione.automazioni.acceseAiuto":
    "This covers rules on a date (“30 days before the due date”) and those running every day or every week. Rules on events (an item is created, changes phase or changes a field) always run.",
  "configurazione.automazioni.sospese":
    "Suspended: timed and recurring rules do not run. When switched back on they catch up with the occurrences of the last 7 days, not older ones.",
  "configurazione.automazioni.ora": "Time of the daily run",
  "configurazione.automazioni.tetto": "Maximum runs per round",
  "configurazione.automazioni.oraAiuto":
    "The day's occurrences fire from the first round after this time, in the organization's time zone. The worker passes every 15 minutes: beyond the limit, the rest goes to the next round without losing anything.",
  "configurazione.automazioni.salva": "Save settings",
  "configurazione.automazioni.salvate": "Settings saved.",
  "configurazione.automazioni.esecuzioni": "Runs",
  "configurazione.automazioni.filtri": "Run filters",
  "configurazione.automazioni.filtroEsito": "Outcome",
  "configurazione.automazioni.filtroProcesso": "Process",
  "configurazione.automazioni.filtroPeriodo": "Period",
  "configurazione.automazioni.tutti": "All",
  "configurazione.automazioni.filtro.problems": "To check (not applied and errors)",
  "configurazione.automazioni.filtro.applied": "Applied",
  "configurazione.automazioni.filtro.not_applied": "Not applied",
  "configurazione.automazioni.filtro.error": "Errors",
  "configurazione.automazioni.periodo": { "one": "Last day", "other": "Last {count} days" },
  "configurazione.automazioni.periodoSempre": "Always",
  "configurazione.automazioni.vuoto": "No runs with these filters.",
  "configurazione.automazioni.altre": "Show more runs",
  "configurazione.automazioni.esito.applied": "Applied",
  "configurazione.automazioni.esito.not_applied": "Not applied",
  "configurazione.automazioni.esito.error": "Error",
  "configurazione.automazioni.giro": "timed round",
  "configurazione.automazioni.causataDa": "caused by {name}",
  "configurazione.automazioni.quando": "when {event}",
  "configurazione.automazioni.occorrenza": "occurrence of {date}",
  "configurazione.automazioni.linkPrima": "The runs of the rules, with their outcome, and the settings of the timed rounds are in",
  "configurazione.automazioni.link": "Automations",
} satisfies Translation<typeof it>;
