// Ritiro delle richieste di approvazione: WithdrawApproval.tsx, Finance.tsx.
import type { Source } from "../types";

export default {
  "withdrawal.budgetWithdrawn": "Ritirato:",
  "withdrawal.button": "Ritira la richiesta di approvazione",
  "withdrawal.buttonBudget": "Ritira il budget per correggerlo",
  "withdrawal.buttonShort": "Ritira",
  "withdrawal.hint": "La decisione non serve più: chi doveva decidere riceve un avviso.",
  "withdrawal.hintStage":
    "La decisione non serve più: la richiesta torna alla fase precedente e chi doveva decidere riceve un avviso.",
  "withdrawal.hintBudget": "La versione torna in bozza: la puoi correggere e mandare di nuovo in approvazione.",
  "withdrawal.hintTransfer": "Il trasferimento risulta ritirato e non conta nei totali.",
  "withdrawal.hintCampaign": "La campagna resta chiusa: puoi riaprirla o chiedere di nuovo l'approvazione.",
  "withdrawal.reason": "Perché la ritiri (resta nella storia)",
  "withdrawal.confirm": "Ritira",
  "withdrawal.cancel": "Annulla",
  "withdrawal.requestedBy": "chiesta da {name}",
  "withdrawal.history": "ha ritirato la richiesta di approvazione (fase {stage}), motivo «{reason}»",
  "withdrawal.historyBack":
    "ha ritirato la richiesta di approvazione (fase {stage}) e la richiesta è tornata in {to}, motivo «{reason}»",
  "withdrawal.stateWithdrawn": "ha ritirato l'approvazione: da {from} torna a {to}, motivo «{comment}»",
  "withdrawal.status.cancelled": "Ritirata",
} satisfies Source;
