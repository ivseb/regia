// Progetti, governo (simulazione «Voltaria»): la change request che chiede scadenza e budget, le date
// scritte a mano nel piano, la scadenza passata senza date di piano, la spesa più avanti del lavoro e le
// conferme prima di azioni che non si disfano.
import type { Source } from "../types";

export default {
  // Change request: nuova scadenza e nuovo budget (facoltativi).
  "projects.governo.cr.proposedEnd": "Nuova scadenza (facoltativa)",
  "projects.governo.cr.proposedBudget": "Nuovo budget (facoltativo)",
  "projects.governo.cr.budgetHelp":
    "L'importo in euro. Qui si dichiara soltanto: il budget cambia con una revisione in Finanza.",
  "projects.governo.cr.endHelp": "Se la change request è approvata, questa diventa la scadenza del progetto.",
  "projects.governo.cr.deadline": "Scadenza: dal {from} al {to}",
  "projects.governo.cr.deadlineNew": "Scadenza: al {to}",
  "projects.governo.cr.budget": "Budget: da {from} a {to}",
  "projects.governo.cr.budgetNew": "Budget: a {to}",
  "projects.governo.cr.budgetViaFinance": "Il budget si aggiorna con una revisione in Finanza.",
  "projects.governo.cr.deadlineApplied": "Approvata: la scadenza del progetto è ora quella nuova.",
  "projects.governo.cr.reason": "Motivo",
  "projects.governo.cr.openTitle": "Change request da decidere",
  "projects.governo.cr.noReason": "Nessun motivo scritto.",

  // Date del piano scritte a mano.
  "projects.governo.dates.start": "Inizio",
  "projects.governo.dates.end": "Fine",
  "projects.governo.dates.save": "Salva le date",
  "projects.governo.dates.help":
    "Puoi scrivere anche date passate. Le voci che dipendono da questa si spostano di conseguenza.",
  "projects.governo.dates.both": "Scrivi sia l'inizio sia la fine.",
  "projects.governo.dates.order": "La fine è prima dell'inizio.",

  // Conferme.
  "projects.governo.confirm.cancel": "Annulla",
  "projects.governo.autoPlan.question": {
    one: "Darò le date a 1 voce: parte da oggi e dura 5 giorni, nel rispetto delle dipendenze. Le voci che hanno già le date non cambiano.",
    other:
      "Darò le date a {count} voci: partono da oggi e durano 5 giorni ciascuna, nel rispetto delle dipendenze. Le voci che hanno già le date non cambiano.",
  },
  "projects.governo.autoPlan.go": "Sì, pianifica",
  "projects.governo.baseline.question":
    "Fissare la baseline? Il piano di oggi diventa il riferimento e non si cambia più: date e stime si modificano solo con una change request approvata.",
  "projects.governo.baseline.go": "Sì, fissa la baseline",
  "projects.governo.report.question": "Inviare lo status report? Una volta inviato non si può più modificare.",
  "projects.governo.report.go": "Sì, invia",

  // Semaforo.
  "projects.overview.reason.spend_ahead": "Il budget speso è molto più avanti del lavoro fatto",
  "projects.governo.reason.pastTargetNoPlan":
    "La scadenza è già passata e il piano non ha date: {days} giorni lavorativi di ritardo",
  "projects.governo.reason.spendAhead": "Budget speso al {spent}% con lavoro fatto al {done}%",
} satisfies Source;
