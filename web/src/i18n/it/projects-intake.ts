// Testi dei gruppi di chiavi «projects.overviewBudget.», «projects.milestonesTable.», «projects.planMode.», «projects.requestProject.», «projects.statusReports.», «projects.incoming.».
import type { Source } from "../types";

export default {
  "projects.overviewBudget.emptyProject":
    "Questo progetto non ha ancora un budget: si crea in Finanza dalla sua richiesta, e lì si sceglie anche il nodo da cui attinge.",
  "projects.milestonesTable.openPlan": "Apri il Piano",
  "projects.planMode.lockedEpic": "Il modo di consegna non si cambia: l'epic è già sulla board del team.",
  "projects.planMode.lockedActivities": "Il modo di consegna non si cambia: il work package ha già delle attività.",
  "projects.requestProject.cancelled.born": "Il progetto {key} di questa richiesta è stato annullato.",

  // Sintesi della richiesta approvata.
  "projects.requestProject.born": "È nato il progetto {key}",
  "projects.requestProject.openProject": "Apri il progetto",

  // Status report: chiedere un aggiornamento al PM.
  "projects.statusReports.ask": "Chiedi un aggiornamento a {names}",
  "projects.statusReports.askHint": "Ricevono un avviso e lo trovano nel loro «Da fare»: il report lo scrivono loro.",
  "projects.statusReports.note": "Nota per il PM (facoltativa)",
  "projects.statusReports.notePlaceholder": "Per esempio: serve per il comitato di giovedì",
  "projects.statusReports.send": "Manda l'avviso a {names}",
  "projects.statusReports.sending": "Invio…",
  "projects.statusReports.cancel": "Annulla",
  "projects.statusReports.sent": "Avviso mandato a {names}.",
  "projects.statusReports.noneSentProject": "Nessuno status report inviato per questo progetto.",
  "projects.statusReports.notify": "{actor} ti chiede di aggiornare lo status report di {key}{quote}",

  // Board del team.
  "projects.incoming.incoming": {
    one: "In arrivo: 1 {name} da accettare",
    other: "In arrivo: {count} {name} da accettare",
  },
  "projects.incoming.openOne": "Apri {key}",
  "projects.incoming.openAll": "Vedili nel backlog",
} satisfies Source;
