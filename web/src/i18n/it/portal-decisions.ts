// Portale: lo sponsor decide dal portale («Tocca a te decidere» e «Da decidere», pages/portal/PortalDecisions.tsx).
// Le chiavi iniziano con «portal.»: vedi web/src/i18n/GLOSSARIO.md e docs/development/texts-and-languages.md.
import type { Source } from "../types";

export default {
  "portal.decisioni.project": "Progetto {key}",
  "portal.decisioni.noProjectStep":
    "Al momento non hai decisioni da prendere per questo progetto. Le nuove richieste di firma compariranno in «Da decidere» nel portale.",
  "portal.azione.fase": "Il progetto {key} è nella fase {fase}.",
  "portal.azione.stato": "Progetto {key} · {state}",
  "portal.azione.documenti": "I tuoi documenti",
  "portal.azione.scrivi": "Scrivi il documento",
  "portal.azione.ora": "Puoi lavorare subito sui documenti da scrivere.",
  "portal.decisioni.title": "Tocca a te decidere",
  "portal.decisioni.what": "Cosa approvi",
  "portal.decisioni.cr.ifApprove":
    "Se approvi: la scadenza proposta diventa quella del progetto, con una nuova baseline. Il budget non cambia con questa firma.",
  "portal.decisioni.cr.ifReject":
    "Se respingi: restano la scadenza e il budget di oggi; la tua motivazione resta nella storia della change request.",
  "portal.decisioni.amount": "Importo totale",
  "portal.decisioni.note": "Nota o condizioni",
  "portal.decisioni.noteHint":
    "Serve per rinviare, per respingere e per approvare con condizioni. Per approvare e basta puoi lasciarla vuota.",
  "portal.decisioni.approve": "Approva",
  "portal.decisioni.conditions": "Approva con condizioni",
  "portal.decisioni.defer": "Rinvia",
  "portal.decisioni.reject": "Respingi",
  "portal.decisioni.inMeeting": "Questa decisione si prende in seduta, non da qui.",
  "portal.decisioni.todo": "Apri «Da fare»",
  "portal.decisioni.done.approved": "Hai approvato «{what}».",
  "portal.decisioni.done.approved_with_conditions": "Hai approvato «{what}» con condizioni.",
  "portal.decisioni.done.deferred": "Hai rinviato «{what}».",
  "portal.decisioni.done.rejected": "Hai respinto «{what}».",
  "portal.steps.title": "Aspettano te",
  "portal.steps.project": "Il progetto è in «{phase}» e il passaggio dopo spetta a te.",
  "portal.steps.return": "Il progetto dice che così non si può fare: decidi come si prosegue.",
  "portal.steps.close": "Chi guida il progetto propone di chiuderlo: decidi tu.",
  "portal.steps.box": "Tocca a te",
  "portal.decisioni.home.title": "Da decidere",
  "portal.decisioni.home.intro": "Queste approvazioni aspettano la tua decisione.",
  "portal.decisioni.home.amount": "Importo {amount}",
  "portal.decisioni.home.open": "Apri e decidi",
  "portal.decisioni.home.openNamed": "Apri e decidi: {title}",
} satisfies Source;
