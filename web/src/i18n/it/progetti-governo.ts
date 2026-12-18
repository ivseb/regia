// Progetti, governo (simulazione «Voltaria»): la change request che chiede scadenza e budget, le date
// scritte a mano nel piano, la scadenza passata senza date di piano, la spesa più avanti del lavoro e le
// conferme prima di azioni che non si disfano.
import type { Source } from "../types";

export default {
  // Change request: nuova scadenza e nuovo budget (facoltativi).
  "progetti.governo.cr.proposedEnd": "Nuova scadenza (facoltativa)",
  "progetti.governo.cr.proposedBudget": "Nuovo budget (facoltativo)",
  "progetti.governo.cr.budgetHelp":
    "L'importo in euro. Qui si dichiara soltanto: il budget cambia con una revisione in Finanza.",
  "progetti.governo.cr.endHelp": "Se la change request è approvata, questa diventa la scadenza del progetto.",
  "progetti.governo.cr.deadline": "Scadenza: dal {from} al {to}",
  "progetti.governo.cr.deadlineNew": "Scadenza: al {to}",
  "progetti.governo.cr.budget": "Budget: da {from} a {to}",
  "progetti.governo.cr.budgetNew": "Budget: a {to}",
  "progetti.governo.cr.budgetViaFinance": "Il budget si aggiorna con una revisione in Finanza.",
  "progetti.governo.cr.deadlineApplied": "Approvata: la scadenza del progetto è ora quella nuova.",
  "progetti.governo.cr.reason": "Motivo",
  "progetti.governo.cr.openTitle": "Change request da decidere",
  "progetti.governo.cr.noReason": "Nessun motivo scritto.",

  // Date del piano scritte a mano.
  "progetti.governo.dates.start": "Inizio",
  "progetti.governo.dates.end": "Fine",
  "progetti.governo.dates.save": "Salva le date",
  "progetti.governo.dates.help":
    "Puoi scrivere anche date passate. Le voci che dipendono da questa si spostano di conseguenza.",
  "progetti.governo.dates.both": "Scrivi sia l'inizio sia la fine.",
  "progetti.governo.dates.order": "La fine è prima dell'inizio.",

  // Conferme.
  "progetti.governo.confirm.cancel": "Annulla",
  "progetti.governo.autoPlan.question": {
    one: "Darò le date a 1 voce: parte da oggi e dura 5 giorni, nel rispetto delle dipendenze. Le voci che hanno già le date non cambiano.",
    other:
      "Darò le date a {count} voci: partono da oggi e durano 5 giorni ciascuna, nel rispetto delle dipendenze. Le voci che hanno già le date non cambiano.",
  },
  "progetti.governo.autoPlan.go": "Sì, pianifica",
  "progetti.governo.baseline.question":
    "Fissare la baseline? Il piano di oggi diventa il riferimento e non si cambia più: date e stime si modificano solo con una change request approvata.",
  "progetti.governo.baseline.go": "Sì, fissa la baseline",
  "progetti.governo.report.question": "Inviare lo status report? Una volta inviato non si può più modificare.",
  "progetti.governo.report.go": "Sì, invia",

  // Semaforo.
  "progetti.overview.reason.spend_ahead": "Il budget speso è molto più avanti del lavoro fatto",
  "progetti.governo.reason.pastTargetNoPlan":
    "La scadenza è già passata e il piano non ha date: {days} giorni lavorativi di ritardo",
  "progetti.governo.reason.spendAhead": "Budget speso al {spent}% con lavoro fatto al {done}%",
} satisfies Source;
