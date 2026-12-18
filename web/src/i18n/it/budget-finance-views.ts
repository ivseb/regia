// Testi dei gruppi di chiavi «budget.crumb.», «budget.finance.», «budget.versions.», «budget.financeView.», «budget.sourceLink.», «budget.sourceLinkAuto.», «budget.whoDecides.».
import type { Source } from "../types";

export default {
  "budget.crumb.finance": "finanza / budget delle richieste",
  "budget.crumb.budgetTree": "budget / budget per area",
  "budget.finance.title": "Finanza",
  "budget.versions.plain": "v{version}",
  "budget.versions.revised": "v{version} (revisione)",
  "budget.versions.forecast": "v{version} (previsione)",
  "budget.financeView.feeds": "Questo esercizio alimenta il budget disponibile del portafoglio ({basis}).",
  "budget.financeView.manualBudget": "Il portafoglio usa un budget impostato a mano.",
  "budget.financeView.useForPortfolio": "Usa questo esercizio per il portafoglio",
  "budget.financeView.portfolioBudget": "Budget del portafoglio",
  "budget.sourceLink.auto": "Proposto dall'unità richiedente: {unit}.",
  "budget.sourceLink.change": "Cambia",
  "budget.sourceLink.no_unit": "La richiesta non ha un'unità richiedente: il nodo si sceglie a mano.",
  "budget.sourceLink.no_node":
    "Né l'unità richiedente né quelle sopra di lei hanno un nodo di budget in questo esercizio: il nodo si sceglie a mano.",
  "budget.sourceLink.no_room":
    "Il nodo dell'unità richiedente non ha abbastanza residuo per questo budget: riducilo, scegli un altro nodo o chiedi un trasferimento.",
  "budget.sourceLink.distributed": "Già dato ai nodi sotto",
  "budget.sourceLinkAuto.noNodes":
    "In questo esercizio non c'è nessun nodo da cui attingere: il budget si crea senza, oppure prima si crea il nodo in «Budget per area».",

  // Budget proposto dalla richiesta: la stima come prima riga, e chi decide dopo l'invio.
  "budget.whoDecides.estimate": "Stima della richiesta: {range}.",
  "budget.whoDecides.estimateUsed": "La prima riga parte dalla stima massima: correggila o dividila se serve.",
  "budget.whoDecides.noEstimate": "La richiesta non ha ancora una stima: scrivi l'importo a mano.",
  "budget.whoDecides.decides": "In approvazione: decide {who}.",
  "budget.whoDecides.decidesHint": "Lo trova nel suo «Da fare»; quando decide, l'esito compare qui e sulla richiesta.",
  "budget.whoDecides.approverRole": "{name} ({role})",
} satisfies Source;
