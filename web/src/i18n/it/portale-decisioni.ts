// Portale: lo sponsor decide dal portale («Tocca a te decidere» e «Da decidere», pages/PortalDecisioni.tsx).
// Le chiavi iniziano con «portale.»: vedi web/src/i18n/GLOSSARIO.md e docs/sviluppo/testi-e-lingue.md.
import type { Source } from "../types";

export default {
  "portale.decisioni.project": "Progetto {key}",
  "portale.decisioni.noProjectStep":
    "Al momento non hai decisioni da prendere per questo progetto. Le nuove richieste di firma compariranno in «Da decidere» nel portale.",
  "portale.azione.fase": "Il progetto {key} è nella fase {fase}.",
  "portale.azione.stato": "Progetto {key} · {state}",
  "portale.azione.documenti": "I tuoi documenti",
  "portale.azione.scrivi": "Scrivi il documento",
  "portale.azione.ora": "Puoi lavorare subito sui documenti da scrivere.",
  "portale.decisioni.title": "Tocca a te decidere",
  "portale.decisioni.what": "Cosa approvi",
  "portale.decisioni.cr.ifApprove":
    "Se approvi: la scadenza proposta diventa quella del progetto, con una nuova baseline. Il budget non cambia con questa firma: si aggiorna con una revisione in Finanza.",
  "portale.decisioni.cr.ifReject":
    "Se respingi: restano la scadenza e il budget di oggi; la tua motivazione resta nella storia della change request.",
  "portale.decisioni.amount": "Importo totale",
  "portale.decisioni.note": "Nota o condizioni",
  "portale.decisioni.noteHint":
    "Serve per rinviare, per respingere e per approvare con condizioni. Per approvare e basta puoi lasciarla vuota.",
  "portale.decisioni.approve": "Approva",
  "portale.decisioni.conditions": "Approva con condizioni",
  "portale.decisioni.defer": "Rinvia",
  "portale.decisioni.reject": "Respingi",
  "portale.decisioni.inSeduta": "Questa decisione si prende in seduta, non da qui.",
  "portale.decisioni.todo": "Apri «Da fare»",
  "portale.decisioni.done.approved": "Hai approvato «{what}».",
  "portale.decisioni.done.approved_with_conditions": "Hai approvato «{what}» con condizioni.",
  "portale.decisioni.done.deferred": "Hai rinviato «{what}».",
  "portale.decisioni.done.rejected": "Hai respinto «{what}».",
  "portale.decisioni.home.title": "Da decidere",
  "portale.decisioni.home.intro": "Queste approvazioni aspettano la tua decisione.",
  "portale.decisioni.home.amount": "Importo {amount}",
  "portale.decisioni.home.open": "Apri e decidi",
  "portale.decisioni.home.openNamed": "Apri e decidi: {title}",
} satisfies Source;
