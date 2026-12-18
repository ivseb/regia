// Tetti del budget: budget in approvazione sullo stesso nodo e stato dell'ultimo esito. Chiavi «budget.tetti.».
import type { Source } from "../types";

export default {
  "budget.tetti.pending": "In approvazione da altri",
  "budget.tetti.pendingExceeds":
    "Con i budget già in approvazione l'area andrebbe oltre lo stanziamento di {amount}: se vengono approvati prima, questo sarà rifiutato.",
  "budget.tetti.outcome.rejected": "respinto",
  "budget.tetti.outcome.deferred": "rinviato",
  "budget.tetti.outcome.withdrawn": "ritirato",
  "budget.tetti.noThreshold":
    "Nessuna soglia configurata e nessun responsabile sopra le due aree: il trasferimento vale subito.",
} satisfies Source;
