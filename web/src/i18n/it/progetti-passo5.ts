// Progetti, passo 5: budget e status report sul progetto, «In arrivo dai progetti», perimetro, ritiro
// della change request in approvazione, tolleranze del progetto (replica/progetti.md §3, §6, §8).
import type { Source } from "../types";

export default {
  "progetti.contesto.costi": "Totale progetto {key}",
  "progetti.contesto.richiesta": "Solo richiesta {key} e relativi impatti",
  "progetti.contesto.contati":
    "Include le richieste collegate e il lavoro delle aree. Ogni costo è contato una sola volta.",
  "progetti.contesto.resto": "Di cui {amount} fuori da questa richiesta",
  "progetti.contesto.stima":
    "Gli impatti descrivono il perimetro e le stime iniziali. Date e avanzamento si gestiscono nelle parti del progetto.",
  "progetti.contesto.apri": "Apri il piano di {key}",
  "progetti.contesto.parte": "Parte {key}",
  "progetti.contesto.iniziale": "Stime iniziali delle aree",
  "progetti.overview.reason.scope_changed": "Voci aggiunte o tolte rispetto alla baseline",

  "progetti.passo5.budget.title": "Budget e costi",
  "progetti.passo5.budget.none":
    "Nessun budget e nessun costo per ora. Il budget del progetto si crea in Finanza, con la chiave del progetto; contano anche quelli delle richieste confluite.",
  "progetti.passo5.budget.openFinance": "Apri in Finanza",
  "progetti.passo5.budget.approved": "Previsto (approvato)",
  "progetti.passo5.budget.pending": "{amount} in approvazione",
  "progetti.passo5.budget.committed": "Impegnato",
  "progetti.passo5.budget.spent": "Speso",
  "progetti.passo5.budget.consumption": "{pct}% del previsto",
  "progetti.passo5.budget.overrun": "Speso e impegnato superano il previsto di {amount} ({pct}% del previsto).",
  "progetti.passo5.budget.forecast": "Previsione a finire",
  "progetti.passo5.budget.versions": "Versioni di budget del progetto e delle richieste",
  "progetti.passo5.budget.version": "Budget {year} · {version}",
  "progetti.passo5.budget.ofApproved": "su {amount}",

  "progetti.passo5.scope.title": "Perimetro cambiato rispetto alla baseline",
  "progetti.passo5.scope.added": "aggiunta dopo la baseline",
  "progetti.passo5.scope.removed": "tolta rispetto alla baseline",

  "progetti.passo5.cr.budget": "Budget del progetto",
  "progetti.passo5.cr.budgetPct": "{pct}% sulla baseline",
  "progetti.passo5.cr.pendingHelp":
    "In attesa della decisione. Se non serve più, puoi ritirarla: la baseline resta quella in vigore.",
  "progetti.passo5.cr.withdrawPending": "Ritira la change request",
  "progetti.passo5.cr.withdrawConfirm":
    "Ritirare la change request? Chi doveva decidere non la troverà più tra le approvazioni.",

  "progetti.passo5.tol.title": "Tolleranze del progetto",
  "progetti.passo5.tol.tenant": "Il progetto usa le tolleranze dell'organizzazione.",
  "progetti.passo5.tol.own": "Il progetto ha tolleranze proprie.",
  "progetti.passo5.tol.edit": "Cambia le tolleranze del progetto",
  "progetti.passo5.tol.help":
    "Valgono solo per questo progetto. Lascia vuoto un campo per usare il valore dell'organizzazione. Le cambiano il PMO, lo sponsor e chi governa il portafoglio.",
  "progetti.passo5.tol.inherit": "dell'organizzazione",
  "progetti.passo5.tol.save": "Salva le tolleranze",

  "progetti.passo5.report.title": "Status report",
  "progetti.passo5.report.none": "Nessuno status report inviato.",
  "progetti.passo5.report.draft": "C'è una bozza in corso.",
  "progetti.passo5.report.next": "Prossimo report entro il {date}",
  "progetti.passo5.report.seen": "visto dallo sponsor",
  "progetti.passo5.report.unseen": "da vedere",
  "progetti.passo5.report.write": "Scrivi lo status report",
  "progetti.passo5.report.open": "Leggi gli status report",
  "progetti.passo5.report.reminder":
    "Il promemoria arriva {days} giorni prima della scadenza, mentre il progetto è in corso.",
  "progetti.passo5.report.workPackages": "Work package chiusi",
  "progetti.passo5.report.milestones": "milestone raggiunte {done} su {total}",
  "progetti.passo5.report.variance": {
    one: "baseline n. {number}: {sign}{count} giorno lavorativo",
    other: "baseline n. {number}: {sign}{count} giorni lavorativi",
  },
  "progetti.passo5.report.noBaseline": "senza baseline",
  "progetti.passo5.report.budgetHidden": "non visibile per il tuo ruolo",
  "progetti.passo5.report.late": {
    one: "in ritardo di {count} giorno lavorativo",
    other: "in ritardo di {count} giorni lavorativi",
  },
  "progetti.passo5.report.overTolerance": {
    one: "+{count} giorno sulla baseline, oltre la tolleranza",
    other: "+{count} giorni sulla baseline, oltre la tolleranza",
  },
  "progetti.passo5.report.risk": "Rischio",
  "progetti.passo5.report.blocked": { one: "{count} voce bloccata", other: "{count} voci bloccate" },
  "progetti.passo5.report.claims": { one: "{count} SAL da accettare", other: "{count} SAL da accettare" },
  "progetti.passo5.report.conflicts": {
    one: "{count} conflitto con altri progetti",
    other: "{count} conflitti con altri progetti",
  },
  "progetti.passo5.report.changes": {
    one: "{count} change request in corso",
    other: "{count} change request in corso",
  },
  "progetti.passo5.report.roles": "ruoli mancanti: {roles}",

  "progetti.passo5.incoming.title": "In arrivo dai progetti",
  "progetti.passo5.incoming.window": "Prossime",
  "progetti.passo5.incoming.weeks": { one: "{count} settimana", other: "{count} settimane" },
  "progetti.passo5.incoming.help":
    "Il lavoro che i progetti hanno pianificato sul team: {name} e attività, prima che arrivino sulla board.",
  "progetti.passo5.incoming.wp": "work package",
  "progetti.passo5.incoming.none": "Nessun lavoro dei progetti pianificato sul team in queste settimane.",
  "progetti.passo5.incoming.proposed": { one: "{count} da accettare", other: "{count} da accettare" },
  "progetti.passo5.incoming.toAccept": "da accettare",
  "progetti.passo5.incoming.effort": { one: "{count} giorno stimato", other: "{count} giorni stimati" },
  "progetti.passo5.incoming.project": "Progetto",
  "progetti.passo5.incoming.onBoard": "Sulla board:",
  "progetti.passo5.incoming.restricted": {
    one: "{count} voce che non puoi leggere",
    other: "{count} voci che non puoi leggere",
  },
} satisfies Source;
