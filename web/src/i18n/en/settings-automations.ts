// Traduzione inglese di it/settings-automations.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-automations";

export default {
  "settings.automazioni.titolo": "Automations",
  "settings.automazioni.processes": "Processes",
  "settings.automazioni.intro":
    "Process rules (“When… then…”) work on their own: here you see every time a rule fired on an item and how it went, and you decide when timed and recurring rules run. Rules are written in the processes.",
  "settings.automazioni.impostazioni": "Settings",
  "settings.automazioni.turnedOn": "Timed and recurring rules on",
  "settings.automazioni.onHelp":
    "This covers rules on a date (“30 days before the due date”) and those running every day or every week. Rules on events (an item is created, changes phase or changes a field) always run.",
  "settings.automazioni.suspended_many":
    "Suspended: timed and recurring rules do not run. When switched back on they catch up with the occurrences of the last 7 days, not older ones.",
  "settings.automazioni.ora": "Time of the daily run",
  "settings.automazioni.ceiling": "Maximum runs per round",
  "settings.automazioni.timeHelp":
    "The day's occurrences fire from the first round after this time, in the organization's time zone. The worker passes every 15 minutes: beyond the limit, the rest goes to the next round without losing anything.",
  "settings.automazioni.salva": "Save settings",
  "settings.automazioni.saved": "Settings saved.",
  "settings.automazioni.executions": "Runs",
  "settings.automazioni.filtri": "Run filters",
  "settings.automazioni.outcomeFilter": "Outcome",
  "settings.automazioni.processFilter": "Process",
  "settings.automazioni.periodFilter": "Period",
  "settings.automazioni.tutti": "All",
  "settings.automazioni.filtro.problems": "To check (not applied and errors)",
  "settings.automazioni.filtro.applied": "Applied",
  "settings.automazioni.filtro.not_applied": "Not applied",
  "settings.automazioni.filtro.error": "Errors",
  "settings.automazioni.periodo": { one: "Last day", other: "Last {count} days" },
  "settings.automazioni.periodAlways": "Always",
  "settings.automazioni.vuoto": "No runs with these filters.",
  "settings.automazioni.altre": "Show more runs",
  "settings.automazioni.esito.applied": "Applied",
  "settings.automazioni.esito.not_applied": "Not applied",
  "settings.automazioni.esito.error": "Error",
  "settings.automazioni.giro": "timed round",
  "settings.automazioni.causedBy": "caused by {name}",
  "settings.automazioni.quando": "when {event}",
  "settings.automazioni.occurrence": "occurrence of {date}",
  "settings.automazioni.linkPrima":
    "The runs of the rules, with their outcome, and the settings of the timed rounds are in",
  "settings.automazioni.link": "Automations",
} satisfies Translation<typeof it>;
