// Progetti: budget e status report sul progetto, «In arrivo dai progetti», perimetro, ritiro
// della change request in approvazione, tolleranze del progetto.
import type { Source } from "../types";

export default {
  "projects.contesto.costi": "Totale progetto {key}",
  "projects.contesto.richiesta": "Solo richiesta {key} e relativi impatti",
  "projects.contesto.contati":
    "Include le richieste collegate e il lavoro delle aree. Ogni costo è contato una sola volta.",
  "projects.contesto.resto": "Di cui {amount} fuori da questa richiesta",
  "projects.contesto.stima":
    "Gli impatti descrivono il perimetro e le stime iniziali. Date e avanzamento si gestiscono nelle parti del progetto.",
  "projects.contesto.apri": "Apri il piano di {key}",
  "projects.contesto.parte": "Parte {key}",
  "projects.contesto.iniziale": "Stime iniziali delle aree",
  "projects.overview.reason.scope_changed": "Voci aggiunte o tolte rispetto alla baseline",

  "projects.passo5.budget.title": "Budget e costi",
  "projects.passo5.budget.none":
    "Nessun budget e nessun costo per ora. Il budget del progetto si crea in Finanza, con la chiave del progetto; contano anche quelli delle richieste confluite.",
  "projects.passo5.budget.openFinance": "Apri in Finanza",
  "projects.passo5.budget.approved": "Previsto (approvato)",
  "projects.passo5.budget.pending": "{amount} in approvazione",
  "projects.passo5.budget.committed": "Impegnato",
  "projects.passo5.budget.spent": "Speso",
  "projects.passo5.budget.consumption": "{pct}% del previsto",
  "projects.passo5.budget.overrun": "Speso e impegnato superano il previsto di {amount} ({pct}% del previsto).",
  "projects.passo5.budget.forecast": "Previsione a finire",
  "projects.passo5.budget.versions": "Versioni di budget del progetto e delle richieste",
  "projects.passo5.budget.version": "Budget {year} · {version}",
  "projects.passo5.budget.ofApproved": "su {amount}",

  "projects.passo5.scope.title": "Perimetro cambiato rispetto alla baseline",
  "projects.passo5.scope.added": "aggiunta dopo la baseline",
  "projects.passo5.scope.removed": "tolta rispetto alla baseline",

  "projects.passo5.cr.budget": "Budget del progetto",
  "projects.passo5.cr.budgetPct": "{pct}% sulla baseline",
  "projects.passo5.cr.pendingHelp":
    "In attesa della decisione. Se non serve più, puoi ritirarla: la baseline resta quella in vigore.",
  "projects.passo5.cr.withdrawPending": "Ritira la change request",
  "projects.passo5.cr.withdrawConfirm":
    "Ritirare la change request? Chi doveva decidere non la troverà più tra le approvazioni.",

  "projects.passo5.tol.title": "Tolleranze del progetto",
  "projects.passo5.tol.tenant": "Il progetto usa le tolleranze dell'organizzazione.",
  "projects.passo5.tol.own": "Il progetto ha tolleranze proprie.",
  "projects.passo5.tol.edit": "Cambia le tolleranze del progetto",
  "projects.passo5.tol.help":
    "Valgono solo per questo progetto. Lascia vuoto un campo per usare il valore dell'organizzazione. Le cambiano il PMO, lo sponsor e chi governa il portafoglio.",
  "projects.passo5.tol.inherit": "dell'organizzazione",
  "projects.passo5.tol.save": "Salva le tolleranze",

  "projects.passo5.report.title": "Status report",
  "projects.passo5.report.none": "Nessuno status report inviato.",
  "projects.passo5.report.draft": "C'è una bozza in corso.",
  "projects.passo5.report.next": "Prossimo report entro il {date}",
  "projects.passo5.report.seen": "visto dallo sponsor",
  "projects.passo5.report.unseen": "da vedere",
  "projects.passo5.report.write": "Scrivi lo status report",
  "projects.passo5.report.open": "Leggi gli status report",
  "projects.passo5.report.reminder":
    "Il promemoria arriva {days} giorni prima della scadenza, mentre il progetto è in corso.",
  "projects.passo5.report.workPackages": "Work package chiusi",
  "projects.passo5.report.milestones": "milestone raggiunte {done} su {total}",
  "projects.passo5.report.variance": {
    one: "baseline n. {number}: {sign}{count} giorno lavorativo",
    other: "baseline n. {number}: {sign}{count} giorni lavorativi",
  },
  "projects.passo5.report.noBaseline": "senza baseline",
  "projects.passo5.report.budgetHidden": "non visibile per il tuo ruolo",
  "projects.passo5.report.late": {
    one: "in ritardo di {count} giorno lavorativo",
    other: "in ritardo di {count} giorni lavorativi",
  },
  "projects.passo5.report.overTolerance": {
    one: "+{count} giorno sulla baseline, oltre la tolleranza",
    other: "+{count} giorni sulla baseline, oltre la tolleranza",
  },
  "projects.passo5.report.risk": "Rischio",
  "projects.passo5.report.blocked": { one: "{count} voce bloccata", other: "{count} voci bloccate" },
  "projects.passo5.report.claims": { one: "{count} SAL da accettare", other: "{count} SAL da accettare" },
  "projects.passo5.report.conflicts": {
    one: "{count} conflitto con altri progetti",
    other: "{count} conflitti con altri progetti",
  },
  "projects.passo5.report.changes": {
    one: "{count} change request in corso",
    other: "{count} change request in corso",
  },
  "projects.passo5.report.roles": "ruoli mancanti: {roles}",

  "projects.passo5.incoming.title": "In arrivo dai progetti",
  "projects.passo5.incoming.window": "Prossime",
  "projects.passo5.incoming.weeks": { one: "{count} settimana", other: "{count} settimane" },
  "projects.passo5.incoming.help":
    "Il lavoro che i progetti hanno pianificato sul team: {name} e attività, prima che arrivino sulla board.",
  "projects.passo5.incoming.wp": "work package",
  "projects.passo5.incoming.none": "Nessun lavoro dei progetti pianificato sul team in queste settimane.",
  "projects.passo5.incoming.proposed": { one: "{count} da accettare", other: "{count} da accettare" },
  "projects.passo5.incoming.toAccept": "da accettare",
  "projects.passo5.incoming.effort": { one: "{count} giorno stimato", other: "{count} giorni stimati" },
  "projects.passo5.incoming.project": "Progetto",
  "projects.passo5.incoming.onBoard": "Sulla board:",
  "projects.passo5.incoming.restricted": {
    one: "{count} voce che non puoi leggere",
    other: "{count} voci che non puoi leggere",
  },
} satisfies Source;
