// Progetti, governo (simulazione «Voltaria»): la change request che chiede scadenza e budget, le date
// scritte a mano nel piano, la scadenza passata senza date di piano, la spesa più avanti del lavoro e le
// conferme prima di azioni che non si disfano.
import type { Source } from "../types";

export default {
  // Change request: nuova scadenza e nuovo budget (facoltativi).
  "projects.governance.cr.proposedEnd": "Nuova scadenza (facoltativa)",
  "projects.governance.cr.proposedBudget": "Nuovo budget (facoltativo)",
  "projects.governance.cr.budgetHelp":
    "Quanto costa il progetto in tutto, su tutti gli anni. Oggi ha {amount}. Chi firma il nuovo budget approva anche la change request: basta una firma.",
  "projects.governance.cr.noBudget":
    "Il progetto non ha ancora un budget approvato: qui l'importo si dichiara soltanto.",
  "projects.governance.cr.oneSignature": "Chi firma il nuovo budget approva anche la change request.",
  "projects.governance.cr.endHelp": "Se la change request è approvata, questa diventa la scadenza del progetto.",
  "projects.governance.cr.deadline": "Scadenza: dal {from} al {to}",
  "projects.governance.cr.deadlineNew": "Scadenza: al {to}",
  "projects.governance.cr.budget": "Budget: da {from} a {to}",
  "projects.governance.cr.budgetNew": "Budget: a {to}",
  "projects.governance.cr.deadlineApplied": "Approvata: la scadenza del progetto è ora quella nuova.",
  "projects.governance.cr.reason": "Motivo",
  "projects.governance.cr.openTitle": "Change request da decidere",
  "projects.governance.cr.noReason": "Nessun motivo scritto.",

  // Date del piano scritte a mano.
  "projects.governance.dates.start": "Inizio",
  "projects.governance.dates.end": "Fine",
  "projects.governance.dates.save": "Salva le date",
  "projects.governance.dates.help":
    "Puoi scrivere anche date passate. Le voci che dipendono da questa si spostano di conseguenza.",
  "projects.governance.dates.both": "Scrivi sia l'inizio sia la fine.",
  "projects.governance.dates.order": "La fine è prima dell'inizio.",

  // Conferme.
  "projects.governance.confirm.cancel": "Annulla",
  "projects.governance.autoPlan.question": {
    one: "Darò le date a 1 voce: parte da oggi e dura 5 giorni, nel rispetto delle dipendenze. Le voci che hanno già le date non cambiano.",
    other:
      "Darò le date a {count} voci: partono da oggi e durano 5 giorni ciascuna, nel rispetto delle dipendenze. Le voci che hanno già le date non cambiano.",
  },
  "projects.governance.autoPlan.go": "Sì, pianifica",
  "projects.governance.baseline.question":
    "Fissare la baseline? Il piano di oggi diventa il riferimento e non si cambia più: date e stime si modificano solo con una change request approvata.",
  "projects.governance.baseline.go": "Sì, fissa la baseline",
  "projects.governance.report.question": "Inviare lo status report? Una volta inviato non si può più modificare.",
  "projects.governance.report.go": "Sì, invia",

  // Semaforo.
  "projects.overview.reason.plan_over_budget": "Il piano costa più del budget approvato",
  "projects.overview.reason.spend_ahead": "Il budget speso è molto più avanti del lavoro fatto",
  "projects.governance.reason.pastTargetNoPlan":
    "La scadenza è già passata e il piano non ha date: {days} giorni lavorativi di ritardo",
  "projects.governance.reason.spendAhead": "Budget speso al {spent}% con lavoro fatto al {done}%",
} satisfies Source;
