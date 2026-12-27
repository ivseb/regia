// Testi dei gruppi di chiavi «budget.crumb.», «budget.finance.», «budget.versions.», «budget.financeView.», «budget.sourceLink.», «budget.sourceLinkAuto.», «budget.whoDecides.».
import type { Source } from "../types";

export default {
  "budget.crumb.finance": "finanza",
  "budget.finance.title": "Finanza",
  "budget.versions.plain": "v{version}",
  "budget.versions.revised": "v{version} (revisione)",
  "budget.versions.forecast": "v{version} (previsione)",
  "budget.sourceLink.auto": "Proposta dal reparto della richiesta: {unit}.",
  "budget.sourceLink.no_unit": "La richiesta non dice da quale reparto parte: scegli tu l'area.",
  "budget.sourceLink.no_node":
    "Né il reparto della richiesta né chi gli sta sopra ha un budget in questo esercizio: scegli tu l'area.",
  "budget.sourceLink.no_room":
    "Al reparto della richiesta non restano abbastanza soldi: riduci il budget, scegli un'altra area o porta lì altri soldi da «Aree».",
  "budget.sourceLinkAuto.noNodes":
    "In questo esercizio nessuna area ha ancora un budget. La bozza si può scrivere lo stesso; il budget alle aree si assegna in «Aree».",

  // Budget proposto dalla richiesta: la stima come prima riga, e chi decide dopo l'invio.
  "budget.whoDecides.estimate": "Stima della richiesta: {range}.",
  "budget.whoDecides.estimateUsed": "La prima riga parte dalla stima massima: correggila o dividila se serve.",
  "budget.whoDecides.noEstimate": "La richiesta non ha ancora una stima: scrivi l'importo a mano.",
  "budget.whoDecides.decides": "In approvazione: decide {who}.",
  "budget.whoDecides.decidesHint": "Lo trova nel suo «Da fare»; quando decide, l'esito compare qui e sulla richiesta.",
  "budget.whoDecides.approverRole": "{name} ({role})",
} satisfies Source;
