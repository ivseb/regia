// Ritiro delle richieste di approvazione (verifica di usabilità, B1): RitiraApprovazione.tsx, Finance.tsx.
import type { Source } from "../types";

export default {
  "ritiro.budgetWithdrawn": "Ritirato:",
  "ritiro.button": "Ritira la richiesta di approvazione",
  "ritiro.buttonShort": "Ritira",
  "ritiro.hint": "La decisione non serve più: chi doveva decidere riceve un avviso.",
  "ritiro.hintStage":
    "La decisione non serve più: la richiesta torna alla fase precedente e chi doveva decidere riceve un avviso.",
  "ritiro.hintBudget": "La versione torna in bozza: la puoi correggere e mandare di nuovo in approvazione.",
  "ritiro.hintTransfer": "Il trasferimento risulta ritirato e non conta nei totali.",
  "ritiro.reason": "Perché la ritiri (resta nella storia)",
  "ritiro.confirm": "Ritira",
  "ritiro.cancel": "Annulla",
  "ritiro.requestedBy": "chiesta da {name}",
  "ritiro.history": "ha ritirato la richiesta di approvazione (fase {stage}), motivo «{reason}»",
  "ritiro.historyBack":
    "ha ritirato la richiesta di approvazione (fase {stage}) e la richiesta è tornata in {to}, motivo «{reason}»",
  "ritiro.stateWithdrawn": "ha ritirato l'approvazione: da {from} torna a {to}, motivo «{comment}»",
  "ritiro.status.cancelled": "Ritirata",
} satisfies Source;
